package service

// Video thumbnail service (editor-style video thumbnails): named
// configs transcode a video asset into one base rendition plus
// optional responsive variants (mobile/tablet/desktop) and extract a
// poster frame per rendition. Rendering runs in the background
// through the jobs manager (or a bounded local worker when no manager
// is wired) so large videos never block a request; delivery answers
// from the rendition rows and the storage cache.

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/imaging"
	"github.com/TonkaGo/TonkaGoCore/internal/jobs"
)

// VideoThumbnailStore is the persistence the video thumbnail service needs.
type VideoThumbnailStore interface {
	List(ctx context.Context) ([]core.VideoThumbnailConfig, error)
	GetByName(ctx context.Context, name string) (*core.VideoThumbnailConfig, error)
	GetByID(ctx context.Context, id int64) (*core.VideoThumbnailConfig, error)
	Insert(ctx context.Context, config core.VideoThumbnailConfig) (core.VideoThumbnailConfig, error)
	Update(ctx context.Context, config core.VideoThumbnailConfig) (core.VideoThumbnailConfig, error)
	Delete(ctx context.Context, id int64) error
	UpsertRendition(ctx context.Context, rendition core.VideoRendition) (core.VideoRendition, error)
	GetRendition(ctx context.Context, assetID int64, configName string, variant int) (*core.VideoRendition, error)
	ListRenditions(ctx context.Context, assetID int64, configName string) ([]core.VideoRendition, error)
	UpdateRenditionStatus(ctx context.Context, assetID int64, configName string, variant int, status, errorText, storageKey, posterKey, checksum string, sizeBytes int64, width, height int) error
	IncrementRenditionAttempts(ctx context.Context, assetID int64, configName string, variant int) error
	DeleteRenditionsForAsset(ctx context.Context, assetID int64) error
}

// VideoBinaryStore is the storage rendering and delivery need.
type VideoBinaryStore interface {
	SaveKey(ctx context.Context, key string, r io.Reader) error
	SaveKeyWithChecksum(ctx context.Context, key string, r io.Reader) (string, int64, error)
	Open(ctx context.Context, key string) (io.ReadCloser, error)
}

// VideoAssetLookup resolves the assets the service renders/delivers.
type VideoAssetLookup interface {
	Get(ctx context.Context, id int64) (*core.Asset, error)
}

// renditionSpec is one concrete output (base or variant) of a config.
type renditionSpec struct {
	variant        int
	media          string
	width          int
	height         int
	mode           string
	format         string
	quality        int
	highResolution float64
	frameTime      float64
	posterFormat   string
}

// VideoThumbnailService manages video thumbnail configs and renders
// their renditions in the background.
type VideoThumbnailService struct {
	store  VideoThumbnailStore
	binary VideoBinaryStore
	assets VideoAssetLookup
	jobs   *jobs.Manager
	root   string // data dir; temp files for ffmpeg live below it

	mu       sync.Mutex
	queue    []renderRequest
	running  map[string]bool
	workerOn bool
}

type renderRequest struct {
	access     core.UserAccess
	userID     int64
	assetID    int64
	configName string
	variant    int
}

func NewVideoThumbnailService(store VideoThumbnailStore, binary VideoBinaryStore, assets VideoAssetLookup, manager *jobs.Manager, dataDir string) *VideoThumbnailService {
	return &VideoThumbnailService{
		store: store, binary: binary, assets: assets, jobs: manager, root: dataDir,
		running: map[string]bool{},
	}
}

// SetJobs wires the background job manager (optional).
func (s *VideoThumbnailService) SetJobs(manager *jobs.Manager) { s.jobs = manager }

// List returns all video configs ordered by group/name.
func (s *VideoThumbnailService) List(ctx context.Context) ([]core.VideoThumbnailConfig, error) {
	return s.store.List(ctx)
}

// GetByName returns nil when the config does not exist.
func (s *VideoThumbnailService) GetByName(ctx context.Context, name string) (*core.VideoThumbnailConfig, error) {
	return s.store.GetByName(ctx, name)
}

// Create validates and stores a config.
func (s *VideoThumbnailService) Create(ctx context.Context, access core.UserAccess, config core.VideoThumbnailConfig) (core.VideoThumbnailConfig, error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.VideoThumbnailConfig{}, core.ErrForbidden
	}
	normalizeVideoConfig(&config)
	if err := validateVideoThumbnailConfig(config, true); err != nil {
		return core.VideoThumbnailConfig{}, err
	}
	created, err := s.store.Insert(ctx, config)
	if err != nil && errors.Is(err, core.ErrConflict) {
		return core.VideoThumbnailConfig{}, core.NewCodedError(409, "conflict", "A configuration with this name already exists.")
	}
	return created, err
}

// Update replaces a config.
func (s *VideoThumbnailService) Update(ctx context.Context, access core.UserAccess, config core.VideoThumbnailConfig) (core.VideoThumbnailConfig, error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.VideoThumbnailConfig{}, core.ErrForbidden
	}
	if err := validateVideoThumbnailConfig(config, false); err != nil {
		return core.VideoThumbnailConfig{}, err
	}
	updated, err := s.store.Update(ctx, config)
	if err != nil && errors.Is(err, core.ErrConflict) {
		return core.VideoThumbnailConfig{}, core.NewCodedError(409, "conflict", "A configuration with this name already exists.")
	}
	return updated, err
}

// Delete removes a config.
func (s *VideoThumbnailService) Delete(ctx context.Context, access core.UserAccess, id int64) error {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.ErrForbidden
	}
	return s.store.Delete(ctx, id)
}

func normalizeVideoConfig(config *core.VideoThumbnailConfig) {
	if config.Mode == "" {
		config.Mode = core.VideoThumbnailModeFit
	}
	if config.Format == "" {
		config.Format = core.VideoFormatAuto
	}
	if config.Quality == 0 {
		config.Quality = 82
	}
	if config.HighResolution == 0 {
		config.HighResolution = 1
	}
	if config.FrameTime == 0 {
		config.FrameTime = core.DefaultVideoFrameTime
	}
	if config.PosterFormat == "" {
		config.PosterFormat = core.ThumbnailFormatJpeg
	}
}

func validateVideoThumbnailConfig(config core.VideoThumbnailConfig, requireName bool) error {
	fields := map[string][]string{}
	if requireName && config.Name == "" {
		fields["name"] = []string{"required"}
	}
	if config.Width < 0 || config.Height < 0 || config.Width > 3840 || config.Height > 2160 {
		fields["width"] = []string{"invalid"}
		fields["height"] = []string{"invalid"}
	}
	if config.Mode != "" && config.Mode != core.VideoThumbnailModeFocus &&
		config.Mode != core.VideoThumbnailModeFit && config.Mode != core.VideoThumbnailModeStretch {
		fields["mode"] = []string{"invalid"}
	}
	if config.Format != "" && config.Format != core.VideoFormatMP4 &&
		config.Format != core.VideoFormatWebM && config.Format != core.VideoFormatAuto {
		fields["format"] = []string{"invalid"}
	}
	if config.PosterFormat != "" && !validThumbnailFormat(config.PosterFormat) {
		fields["poster_format"] = []string{"invalid"}
	}
	if config.Quality < 0 || config.Quality > 100 {
		fields["quality"] = []string{"invalid"}
	}
	if config.HighResolution != 0 && !validThumbnailHighResolution(config.HighResolution) {
		fields["high_resolution"] = []string{"invalid"}
	}
	if config.FrameTime < 0 || config.FrameTime > 86400 {
		fields["frame_time"] = []string{"invalid"}
	}
	if len(config.ResponsiveVariants) > 10 {
		fields["responsive_variants"] = []string{"too_many"}
	}
	seen := map[string]bool{}
	for _, variant := range config.ResponsiveVariants {
		if seen[variant.Media] {
			fields["responsive_variants"] = []string{"duplicate_media_query"}
			break
		}
		seen[variant.Media] = true
		if !thumbnailMediaQuery.MatchString(variant.Media) ||
			variant.Width < 1 || variant.Width > 3840 ||
			variant.Height < 1 || variant.Height > 2160 {
			fields["responsive_variants"] = []string{"invalid"}
			break
		}
		if variant.Format != "" && variant.Format != core.VideoFormatMP4 && variant.Format != core.VideoFormatWebM {
			fields["responsive_variants"] = []string{"invalid_format"}
			break
		}
		if variant.Quality < 0 || variant.Quality > 100 {
			fields["responsive_variants"] = []string{"invalid_quality"}
			break
		}
		if variant.HighResolution != 0 && !validThumbnailHighResolution(variant.HighResolution) {
			fields["responsive_variants"] = []string{"invalid_high_resolution"}
			break
		}
		if variant.FrameTime != nil && (*variant.FrameTime < 0 || *variant.FrameTime > 86400) {
			fields["responsive_variants"] = []string{"invalid_frame_time"}
			break
		}
	}
	if len(fields) > 0 {
		return &ValidationError{Message: "Invalid video thumbnail configuration.", Fields: fields}
	}
	return nil
}

// specsFor expands a config into its renditions.
func specsFor(config core.VideoThumbnailConfig) []renditionSpec {
	normalizeVideoConfig(&config)
	base := renditionSpec{
		variant: -1, width: config.Width, height: config.Height,
		mode: config.Mode, format: config.Format, quality: config.Quality,
		highResolution: config.HighResolution, frameTime: config.FrameTime,
		posterFormat: config.PosterFormat,
	}
	specs := []renditionSpec{base}
	if config.Responsive {
		for index, variant := range config.ResponsiveVariants {
			spec := renditionSpec{
				variant: index, media: variant.Media,
				width: variant.Width, height: variant.Height,
				mode: config.Mode, format: config.Format, quality: config.Quality,
				highResolution: config.HighResolution, frameTime: config.FrameTime,
				posterFormat: config.PosterFormat,
			}
			if variant.Format != "" {
				spec.format = variant.Format
			}
			if variant.Quality != 0 {
				spec.quality = variant.Quality
			}
			if variant.HighResolution != 0 {
				spec.highResolution = variant.HighResolution
			}
			if variant.FrameTime != nil {
				spec.frameTime = *variant.FrameTime
			}
			specs = append(specs, spec)
		}
	}
	return specs
}

func resolveVideoFormat(format string, _ string) string {
	switch format {
	case core.VideoFormatMP4, core.VideoFormatWebM:
		return format
	}
	// auto: prefer MP4 (broad device support).
	return core.VideoFormatMP4
}

func videoMime(format string) string {
	if format == core.VideoFormatWebM {
		return "video/webm"
	}
	return "video/mp4"
}

func videoExt(format string) string {
	if format == core.VideoFormatWebM {
		return "webm"
	}
	return "mp4"
}

// DeleteRenditionsForAsset removes every rendition of one asset
// (all configs/variants) so previews regenerate from the current
// file content on the next request.
func (s *VideoThumbnailService) DeleteRenditionsForAsset(ctx context.Context, assetID int64) error {
	return s.store.DeleteRenditionsForAsset(ctx, assetID)
}

// Renditions returns the stored renditions of one asset under a config.
func (s *VideoThumbnailService) Renditions(ctx context.Context, access core.UserAccess, assetID int64, configName string) ([]core.VideoRendition, error) {
	asset, err := s.assets.Get(ctx, assetID)
	if err != nil {
		return nil, err
	}
	if asset == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightView); err != nil {
		return nil, err
	}
	return s.store.ListRenditions(ctx, assetID, configName)
}

// maxAutoRenditionAttempts caps automatic re-renders of a failed
// rendition (manual renders reset the counter via upsert).
const maxAutoRenditionAttempts = 3

// ensureQueued starts the background rendering of one asset/config
// when the delivery path finds nothing usable: no rendition row,
// an errored rendition, or a done row without the requested payload
// (poster/video). It is the automatic trigger behind OpenPoster and
// OpenRendition so a poster request alone starts the render — the
// studio polls and the poster appears once the rendition is done.
// Dedup: a queued/rendering row or an already running local job
// suppresses a new enqueue; errors retry on the next request.
// access/userID are only used for the manual enqueue's rights check
// and job ownership; the automatic path needs no save right because
// delivery already required the view right.
func (s *VideoThumbnailService) ensureQueued(ctx context.Context, access core.UserAccess, userID int64, asset *core.Asset, configName string, variant int) {
	if asset == nil || asset.Type != core.AssetTypeVideo {
		return
	}
	rendition, err := s.store.GetRendition(ctx, asset.ID, configName, variant)
	if err != nil {
		return
	}
	if rendition != nil {
		switch rendition.Status {
		case core.VideoRenditionDone:
			// Done but payload missing (poster or video key empty):
			// fall through and re-render.
			if rendition.PosterKey != "" && rendition.StorageKey != "" {
				return
			}
		case core.VideoRenditionQueued, core.VideoRenditionRendering:
			return
		case core.VideoRenditionError:
			if rendition.Attempts >= maxAutoRenditionAttempts {
				return
			}
			// Retry on request, but not in a tight loop: a permanently
			// failing rendition must not re-transcode on every poll.
			if updated, err := time.Parse(time.RFC3339, rendition.UpdatedAt); err == nil && time.Since(updated) < time.Minute {
				return
			}
		default:
			return
		}
	}
	s.enqueueAuto(ctx, access, userID, asset, configName, variant)
}

// enqueueAuto schedules rendering without the manual save-right
// check. A whole-config render (-1) is enqueued as renderAll; a
// single variant only renders that variant. Job ownership uses
// userID 0 (system) when called from a delivery request without a
// session user, which the jobs manager accepts.
func (s *VideoThumbnailService) enqueueAuto(ctx context.Context, access core.UserAccess, userID int64, asset *core.Asset, configName string, variant int) {
	config, err := s.store.GetByName(ctx, configName)
	if err != nil || config == nil {
		return
	}
	// Only -1 means "render the whole config"; any other negative value
	// is not a valid request and must not fall through to render all
	// specs (a caller could otherwise pass e.g. -2 to force a full
	// transcode instead of a single variant).
	if variant < -1 {
		return
	}
	specs := specsFor(*config)
	if variant >= 0 {
		// One variant only: it must exist in the config (like
		// EnqueueOne), and only that spec is marked queued — the
		// started job renders just this one.
		var selected []renditionSpec
		for _, spec := range specs {
			if spec.variant == variant {
				selected = append(selected, spec)
			}
		}
		if len(selected) == 0 {
			return
		}
		specs = selected
	}
	for _, spec := range specs {
		// Never reset a finished rendition: UpsertRendition replaces
		// the whole row, so a done variant would lose its payload.
		// Only missing/errored rows become queued (retry).
		attempts := 0
		if existing, err := s.store.GetRendition(ctx, asset.ID, configName, spec.variant); err == nil && existing != nil {
			attempts = existing.Attempts
			switch existing.Status {
			case core.VideoRenditionDone, core.VideoRenditionQueued, core.VideoRenditionRendering:
				continue
			}
		}
		if _, err := s.store.UpsertRendition(ctx, core.VideoRendition{
			AssetID: asset.ID, ConfigName: configName, Variant: spec.variant,
			Media: spec.media, Format: resolveVideoFormat(spec.format, asset.MimeType),
			Width: spec.width, Height: spec.height, Status: core.VideoRenditionQueued, Attempts: attempts,
		}); err != nil {
			return
		}
	}
	req := renderRequest{access: access, userID: userID, assetID: asset.ID, configName: configName, variant: variant}
	if s.jobs != nil {
		if variant < 0 {
			_, _ = s.jobs.StartOwned(userID, "video-render:"+configName, func(ctx context.Context, report jobs.Reporter) error {
				return s.renderAll(ctx, req, report)
			})
		} else {
			_, _ = s.jobs.StartOwned(userID, fmt.Sprintf("video-render:%s:%d", configName, variant), func(ctx context.Context, report jobs.Reporter) error {
				return s.renderVariant(ctx, req)
			})
		}
		return
	}
	s.enqueueLocal(req)
}

// EnqueueRendered schedules the background rendering of all renditions
// of one asset under one config and returns the job id ("" when the
// local worker picked it up without a manager).
func (s *VideoThumbnailService) EnqueueRendered(ctx context.Context, access core.UserAccess, userID, assetID int64, configName string) (string, error) {
	config, err := s.store.GetByName(ctx, configName)
	if err != nil {
		return "", err
	}
	if config == nil {
		return "", core.ErrNotFound
	}
	asset, err := s.assets.Get(ctx, assetID)
	if err != nil {
		return "", err
	}
	if asset == nil || asset.Type != core.AssetTypeVideo {
		return "", fmt.Errorf("%w: only videos have video thumbnails", core.ErrConflict)
	}
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightSave); err != nil {
		return "", err
	}
	// Mark only missing/errored renditions queued so the studio can
	// show progress before the worker starts; done, queued and
	// rendering variants keep their state and no duplicate job runs.
	pending := false
	for _, spec := range specsFor(*config) {
		if existing, err := s.store.GetRendition(ctx, assetID, configName, spec.variant); err == nil && existing != nil {
			switch existing.Status {
			case core.VideoRenditionDone, core.VideoRenditionQueued, core.VideoRenditionRendering:
				continue
			}
		}
		pending = true
		if _, err := s.store.UpsertRendition(ctx, core.VideoRendition{
			AssetID: assetID, ConfigName: configName, Variant: spec.variant,
			Media: spec.media, Format: resolveVideoFormat(spec.format, asset.MimeType),
			Width: spec.width, Height: spec.height, Status: core.VideoRenditionQueued,
		}); err != nil {
			return "", err
		}
	}
	if !pending {
		return "", nil
	}
	req := renderRequest{access: access, userID: userID, assetID: assetID, configName: configName, variant: -1}
	if s.jobs != nil {
		return s.jobs.StartOwned(userID, "video-render:"+configName, func(ctx context.Context, report jobs.Reporter) error {
			return s.renderAll(ctx, req, report)
		})
	}
	s.enqueueLocal(req)
	return "", nil
}

// EnqueueOne schedules a single variant (-1 = base).
func (s *VideoThumbnailService) EnqueueOne(ctx context.Context, access core.UserAccess, userID, assetID int64, configName string, variant int) (string, error) {
	config, err := s.store.GetByName(ctx, configName)
	if err != nil {
		return "", err
	}
	if config == nil {
		return "", core.ErrNotFound
	}
	asset, err := s.assets.Get(ctx, assetID)
	if err != nil {
		return "", err
	}
	if asset == nil || asset.Type != core.AssetTypeVideo {
		return "", fmt.Errorf("%w: only videos have video thumbnails", core.ErrConflict)
	}
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightSave); err != nil {
		return "", err
	}
	specs := specsFor(*config)
	found := false
	for _, spec := range specs {
		if spec.variant == variant {
			found = true
			break
		}
	}
	if !found {
		return "", core.ErrNotFound
	}
	if existing, err := s.store.GetRendition(ctx, assetID, configName, variant); err == nil && existing != nil {
		switch existing.Status {
		case core.VideoRenditionDone, core.VideoRenditionQueued, core.VideoRenditionRendering:
			return "", nil
		}
	}
	req := renderRequest{access: access, userID: userID, assetID: assetID, configName: configName, variant: variant}
	if s.jobs != nil {
		return s.jobs.StartOwned(userID, fmt.Sprintf("video-render:%s:%d", configName, variant), func(ctx context.Context, report jobs.Reporter) error {
			return s.renderVariant(ctx, req)
		})
	}
	s.enqueueLocal(req)
	return "", nil
}

func (s *VideoThumbnailService) enqueueLocal(req renderRequest) {
	s.mu.Lock()
	key := fmt.Sprintf("%d:%s:%d", req.assetID, req.configName, req.variant)
	if s.running[key] {
		s.mu.Unlock()
		return
	}
	s.queue = append(s.queue, req)
	start := !s.workerOn
	if start {
		s.workerOn = true
	}
	s.mu.Unlock()
	if start {
		go s.localWorker()
	}
}

func (s *VideoThumbnailService) localWorker() {
	for {
		s.mu.Lock()
		if len(s.queue) == 0 {
			s.workerOn = false
			s.mu.Unlock()
			return
		}
		req := s.queue[0]
		s.queue = s.queue[1:]
		key := fmt.Sprintf("%d:%s:%d", req.assetID, req.configName, req.variant)
		s.running[key] = true
		s.mu.Unlock()

		ctx := context.Background()
		var err error
		if req.variant < 0 {
			err = s.renderAll(ctx, req, nil)
		} else {
			err = s.renderVariant(ctx, req)
		}
		_ = err // status is persisted per rendition

		s.mu.Lock()
		delete(s.running, key)
		s.mu.Unlock()
	}
}

func (s *VideoThumbnailService) renderAll(ctx context.Context, req renderRequest, report jobs.Reporter) error {
	config, err := s.store.GetByName(ctx, req.configName)
	if err != nil {
		return err
	}
	if config == nil {
		return core.ErrNotFound
	}
	specs := specsFor(*config)
	var firstErr error
	for index, spec := range specs {
		if report != nil {
			report(index*100/max(len(specs), 1), fmt.Sprintf("video-render:%s:%d", req.configName, spec.variant))
		}
		variantReq := req
		variantReq.variant = spec.variant
		if err := s.renderVariant(ctx, variantReq); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if report != nil {
		report(100, "video-render:done")
	}
	return firstErr
}

func (s *VideoThumbnailService) renderVariant(ctx context.Context, req renderRequest) error {
	config, err := s.store.GetByName(ctx, req.configName)
	if err != nil {
		return err
	}
	if config == nil {
		return core.ErrNotFound
	}
	specs := specsFor(*config)
	var spec *renditionSpec
	for index := range specs {
		if specs[index].variant == req.variant {
			spec = &specs[index]
			break
		}
	}
	if spec == nil {
		return core.ErrNotFound
	}
	_ = s.store.IncrementRenditionAttempts(ctx, req.assetID, req.configName, spec.variant)
	_ = s.store.UpdateRenditionStatus(ctx, req.assetID, req.configName, spec.variant,
		core.VideoRenditionRendering, "", "", "", "", 0, 0, 0)

	fail := func(err error) error {
		// Store a fixed message: the raw tool/filesystem error (ffmpeg
		// output, data and temp paths) is delivered to asset viewers via
		// the rendition's Error field, so keep the detail in the log only.
		slog.ErrorContext(ctx, "video rendition failed", "asset", req.assetID, "config", req.configName, "variant", spec.variant, "error", err)
		_ = s.store.UpdateRenditionStatus(ctx, req.assetID, req.configName, spec.variant,
			core.VideoRenditionError, "Rendering failed.", "", "", "", 0, 0, 0)
		return err
	}

	asset, err := s.assets.Get(ctx, req.assetID)
	if err != nil {
		return fail(err)
	}
	if asset == nil {
		return fail(core.ErrNotFound)
	}
	reader, err := s.binary.Open(ctx, asset.StorageKey)
	if err != nil {
		return fail(err)
	}
	sourcePath, err := s.materialize(ctx, reader)
	_ = reader.Close()
	if err != nil {
		return fail(err)
	}
	defer func() { _ = os.Remove(sourcePath) }()

	if !imaging.FFmpegAvailable() {
		return fail(fmt.Errorf("ffmpeg not available"))
	}

	format := resolveVideoFormat(spec.format, asset.MimeType)
	width, height := spec.width, spec.height
	if width == 0 || height == 0 {
		info, err := imaging.ProbeVideo(ctx, sourcePath)
		if err != nil {
			return fail(err)
		}
		width, height = videoTargetSize(info.Width, info.Height, spec.width, spec.height, spec.highResolution)
	}

	// ffmpeg derives the output format from the file extension, so
	// the temp file must carry the rendition extension.
	tmpOut, err := os.CreateTemp(s.tempRoot(), "video-*."+videoExt(format))
	if err != nil {
		return fail(err)
	}
	outPath := tmpOut.Name()
	_ = tmpOut.Close()
	defer func() { _ = os.Remove(outPath) }()

	err = imaging.TranscodeVideo(ctx, sourcePath, outPath, imaging.VideoTranscodeOptions{
		Width: width, Height: height, Mode: spec.mode, Format: format,
		Quality: spec.quality, HighResolution: spec.highResolution,
		PreserveColor: config.PreserveColor,
	})
	if err != nil {
		return fail(err)
	}

	posterFormat := spec.posterFormat
	if posterFormat == "" || posterFormat == core.ThumbnailFormatAuto || posterFormat == core.ThumbnailFormatOriginal {
		posterFormat = core.ThumbnailFormatJpeg
	}
	poster, err := imaging.ExtractVideoFrameScaled(ctx, sourcePath, spec.frameTime, imaging.Operation{
		Width: width, Height: height, Mode: spec.mode, Format: posterFormat,
		Quality: spec.quality, PreserveColor: config.PreserveColor,
		PreserveMetadata: config.PreserveMetadata,
	})
	if err != nil {
		return fail(err)
	}

	fingerprint := sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%s:%s:%d:%g:%s:%s",
		width, height, spec.mode, format, spec.quality, spec.highResolution, asset.Checksum, spec.posterFormat)))
	posterExt := posterExtension(posterFormat)
	storageKey := fmt.Sprintf("video-thumbs/%d/%s/%s-%x.%s", asset.ID, config.Name, asset.Checksum, fingerprint, videoExt(format))
	posterKey := fmt.Sprintf("video-thumbs/%d/%s/%s-%x-poster.%s", asset.ID, config.Name, asset.Checksum, fingerprint, posterExt)

	outFile, err := os.Open(outPath)
	if err != nil {
		return fail(err)
	}
	checksum, size, err := s.binary.SaveKeyWithChecksum(ctx, storageKey, outFile)
	_ = outFile.Close()
	if err != nil {
		return fail(err)
	}
	if err := s.binary.SaveKey(ctx, posterKey, strings.NewReader(string(poster))); err != nil {
		return fail(err)
	}
	return s.store.UpdateRenditionStatus(ctx, req.assetID, req.configName, spec.variant,
		core.VideoRenditionDone, "", storageKey, posterKey, checksum, size, width, height)
}

func (s *VideoThumbnailService) materialize(_ context.Context, reader io.Reader) (string, error) {
	tmp, err := os.CreateTemp(s.tempRoot(), "video-src-*")
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(tmp, reader); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

func (s *VideoThumbnailService) tempRoot() string {
	root := s.root
	if root == "" {
		root = os.TempDir()
	}
	if err := os.MkdirAll(filepath.Join(root, "video-tmp"), 0o755); err == nil {
		return filepath.Join(root, "video-tmp")
	}
	return os.TempDir()
}

func posterExtension(format string) string {
	switch format {
	case core.ThumbnailFormatPng:
		return "png"
	case core.ThumbnailFormatWebp:
		return "webp"
	default:
		return "jpg"
	}
}

// OpenRendition delivers one rendered rendition (protected delivery).
func (s *VideoThumbnailService) OpenRendition(ctx context.Context, access core.UserAccess, assetID int64, configName string, variant int) (string, string, io.ReadCloser, error) {
	asset, err := s.assets.Get(ctx, assetID)
	if err != nil {
		return "", "", nil, err
	}
	if asset == nil {
		return "", "", nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightView); err != nil {
		return "", "", nil, err
	}
	rendition, err := s.store.GetRendition(ctx, assetID, configName, variant)
	if err != nil {
		return "", "", nil, err
	}
	if rendition == nil || rendition.Status != core.VideoRenditionDone || rendition.StorageKey == "" {
		s.ensureQueued(ctx, access, 0, asset, configName, variant)
		return "", "", nil, core.ErrNotFound
	}
	reader, err := s.binary.Open(ctx, rendition.StorageKey)
	if err != nil {
		return "", "", nil, err
	}
	return videoMime(rendition.Format), rendition.StorageKey, reader, nil
}

// OpenPoster delivers the poster frame of one rendition.
func (s *VideoThumbnailService) OpenPoster(ctx context.Context, access core.UserAccess, assetID int64, configName string, variant int) (string, io.ReadCloser, error) {
	asset, err := s.assets.Get(ctx, assetID)
	if err != nil {
		return "", nil, err
	}
	if asset == nil {
		return "", nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightView); err != nil {
		return "", nil, err
	}
	rendition, err := s.store.GetRendition(ctx, assetID, configName, variant)
	if err != nil {
		return "", nil, err
	}
	if rendition == nil || rendition.PosterKey == "" {
		s.ensureQueued(ctx, access, 0, asset, configName, variant)
		return "", nil, core.ErrNotFound
	}
	reader, err := s.binary.Open(ctx, rendition.PosterKey)
	if err != nil {
		return "", nil, err
	}
	return "image/jpeg", reader, nil
}

// OpenRenditionPublic delivers a rendition for the public site. The
// caller (web router) applies the same public-reference rule as for
// image thumbnails before calling.
func (s *VideoThumbnailService) OpenRenditionPublic(ctx context.Context, assetID int64, configName string, variant int) (string, io.ReadCloser, error) {
	rendition, err := s.store.GetRendition(ctx, assetID, configName, variant)
	if err != nil {
		return "", nil, err
	}
	if rendition == nil || rendition.Status != core.VideoRenditionDone || rendition.StorageKey == "" {
		return "", nil, core.ErrNotFound
	}
	reader, err := s.binary.Open(ctx, rendition.StorageKey)
	if err != nil {
		return "", nil, err
	}
	return videoMime(rendition.Format), reader, nil
}

// OpenPosterPublic delivers the poster frame for the public site.
// The caller applies the public-reference rule first (see web router).
func (s *VideoThumbnailService) OpenPosterPublic(ctx context.Context, assetID int64, configName string, variant int) (io.ReadCloser, error) {
	rendition, err := s.store.GetRendition(ctx, assetID, configName, variant)
	if err != nil {
		return nil, err
	}
	if rendition == nil || rendition.PosterKey == "" {
		return nil, core.ErrNotFound
	}
	return s.binary.Open(ctx, rendition.PosterKey)
}

// PosterKey returns the poster storage key of a done rendition.
func (s *VideoThumbnailService) PosterKey(ctx context.Context, assetID int64, configName string, variant int) (string, error) {
	rendition, err := s.store.GetRendition(ctx, assetID, configName, variant)
	if err != nil {
		return "", err
	}
	if rendition == nil {
		return "", nil
	}
	return rendition.PosterKey, nil
}
