package service

// Thumbnail rendering and image editing for the asset service
// (ARCHITECTURE.md §8, Phase 3): thumbnails are rendered on demand with
// the focus point from the metadata and cached in the storage; image
// edits create a new version (the original stays in the history).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"math"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/imaging"
)

// Thumbnail renders one thumbnail config for an asset (images only) and
// caches the result in the storage under thumbs/<asset>/<config>. The
// focus point from the metadata steers the crop (mode focus).
func (s *AssetService) Thumbnail(ctx context.Context, access core.UserAccess, id int64, config core.ThumbnailConfig) (string, string, io.ReadCloser, error) {
	return s.ThumbnailVariant(ctx, access, id, config, -1)
}

// ThumbnailRegion renders a thumbnail config for the studio preview of
// an image editable crop (region pre-crops the source).
func (s *AssetService) ThumbnailRegion(ctx context.Context, access core.UserAccess, id int64, config core.ThumbnailConfig, region *imaging.Region) (string, string, io.ReadCloser, error) {
	return s.thumbnailRendition(ctx, access, id, config, -1, 0, region)
}

// ThumbnailVariant renders the base thumbnail or a media-specific variant.
func (s *AssetService) ThumbnailVariant(ctx context.Context, access core.UserAccess, id int64, config core.ThumbnailConfig, variantIndex int) (string, string, io.ReadCloser, error) {
	return s.thumbnailVariant(ctx, access, id, config, variantIndex, 0)
}

// DownloadVariant renders a one-off custom variant for the studio
// download panel (editor-style "Benutzerdefinierter Download"):
// width/height/mode/format/quality from the request, rendered
// through the same pipeline (and cache) as named thumbnails. The
// synthesized config carries no transformations, so the legacy
// size/mode path applies. Custom download outputs are not persisted.
func (s *AssetService) DownloadVariant(ctx context.Context, access core.UserAccess, id int64, width, height int, mode, format string, quality int) (string, string, io.ReadCloser, error) {
	if width < 1 || width > 8192 || height < 1 || height > 8192 {
		return "", "", nil, fmt.Errorf("%w: invalid download size", core.ErrInvalid)
	}
	if mode != core.ThumbnailModeFocus && mode != core.ThumbnailModeFit && mode != core.ThumbnailModeStretch {
		return "", "", nil, fmt.Errorf("%w: invalid download mode", core.ErrInvalid)
	}
	if !validThumbnailFormat(format) {
		return "", "", nil, fmt.Errorf("%w: invalid download format", core.ErrInvalid)
	}
	if quality < 1 || quality > 100 {
		return "", "", nil, fmt.Errorf("%w: invalid download quality", core.ErrInvalid)
	}
	return s.Thumbnail(ctx, access, id, core.ThumbnailConfig{
		Name: "custom-download", Width: width, Height: height,
		Mode: mode, Format: format, Quality: quality, HighResolution: 1,
		PreserveAnimation: true,
	})
}

func thumbnailVariantConfig(config core.ThumbnailConfig, variantIndex int) (core.ThumbnailConfig, error) {
	if variantIndex >= 0 {
		if variantIndex >= len(config.Responsive) {
			return core.ThumbnailConfig{}, core.ErrNotFound
		}
		variant := config.Responsive[variantIndex]
		baseWidth, baseHeight := config.Width, config.Height
		config.Transformations = append([]core.ThumbnailTransform(nil), config.Transformations...)
		scaleTransformations := config.PipelineOnly == nil || !*config.PipelineOnly
		if options := variant.Options; options != nil {
			if options.Mode != "" {
				config.Mode = options.Mode
			}
			if options.Format != "" {
				config.Format = options.Format
			}
			if options.Quality != 0 {
				config.Quality = options.Quality
			}
			if options.HighResolution != 0 {
				config.HighResolution = options.HighResolution
			}
			if options.Transformations != nil {
				config.Transformations = append([]core.ThumbnailTransform(nil), (*options.Transformations)...)
				scaleTransformations = false
			}
			if options.PreserveColor != nil {
				config.PreserveColor = *options.PreserveColor
			}
			if options.ForceICC != nil {
				config.ForceICC = *options.ForceICC
			}
			if options.PreserveMetadata != nil {
				config.PreserveMetadata = *options.PreserveMetadata
			}
			if options.UseCropbox != nil {
				config.UseCropbox = *options.UseCropbox
			}
			if options.PreserveAnimation != nil {
				config.PreserveAnimation = *options.PreserveAnimation
			}
			if options.Downloadable != nil {
				config.Downloadable = *options.Downloadable
			}
			if options.RasterizeSVG != nil {
				config.RasterizeSVG = *options.RasterizeSVG
			}
		}
		if scaleTransformations && len(config.Transformations) > 0 {
			scaleX := float64(variant.Width) / float64(baseWidth)
			scaleY := float64(variant.Height) / float64(baseHeight)
			for index := range config.Transformations {
				step := &config.Transformations[index]
				switch step.Type {
				case "cover", "resize", "contain":
					step.Width = max(1, int(float64(step.Width)*scaleX))
					step.Height = max(1, int(float64(step.Height)*scaleY))
				case "scale_width":
					step.Width = max(1, int(float64(step.Width)*scaleX))
				case "scale_height":
					step.Height = max(1, int(float64(step.Height)*scaleY))
				}
			}
		}
		config.Width = variant.Width
		config.Height = variant.Height
	}
	return config, nil
}

// ThumbnailDensitySafe reports whether a density variant is guaranteed not to
// exceed the image pipeline's pixel limit, using conservative size bounds.
func ThumbnailDensitySafe(config core.ThumbnailConfig, variantIndex int, asset core.Asset, density float64) bool {
	if density != 1 && density != 2 {
		return false
	}
	config, err := thumbnailVariantConfig(config, variantIndex)
	if err != nil {
		return false
	}
	maxWidth, maxHeight := float64(config.Width), float64(config.Height)
	if len(config.Transformations) > 0 || (config.PipelineOnly != nil && *config.PipelineOnly) {
		minWidth, minHeight := 1.0, 1.0
		maxWidth, maxHeight = 64_000_000, 64_000_000
		if asset.Width != nil && asset.Height != nil && *asset.Width > 0 && *asset.Height > 0 {
			maxWidth, maxHeight = float64(*asset.Width), float64(*asset.Height)
			if !config.UseCropbox {
				minWidth, minHeight = maxWidth, maxHeight
			}
		}
		for _, step := range config.Transformations {
			switch step.Type {
			case "cover", "resize", "crop":
				minWidth, maxWidth = float64(step.Width), float64(step.Width)
				minHeight, maxHeight = float64(step.Height), float64(step.Height)
			case "contain":
				minWidth, minHeight = 1, 1
				maxWidth, maxHeight = float64(step.Width), float64(step.Height)
			case "scale_width":
				minHeight = math.Max(1, math.Floor(minHeight*float64(step.Width)/maxWidth))
				maxHeight = math.Ceil(maxHeight * float64(step.Width) / minWidth)
				minWidth, maxWidth = float64(step.Width), float64(step.Width)
			case "scale_height":
				minWidth = math.Max(1, math.Floor(minWidth*float64(step.Height)/maxHeight))
				maxWidth = math.Ceil(maxWidth * float64(step.Height) / minHeight)
				minHeight, maxHeight = float64(step.Height), float64(step.Height)
			case "trim":
				minWidth, minHeight = 1, 1
			case "grayscale", "sepia", "sharpen", "watermark":
			default:
				return false
			}
			if minWidth < 1 || minHeight < 1 || maxWidth < 1 || maxHeight < 1 {
				return false
			}
		}
	}
	return math.Ceil(maxWidth*density)*math.Ceil(maxHeight*density) <= 64_000_000
}

// maxImageSourceBytes bounds the image file read into memory for
// thumbnails and edits (uploads may be gigabytes; four concurrent
// jobs must not exhaust the process).
const maxImageSourceBytes = 256 << 20

// readImageSource buffers an image source within maxImageSourceBytes:
// the stored size is checked first, the reader is limited as well.
func readImageSource(reader io.Reader, storedSize int64) ([]byte, error) {
	if storedSize > maxImageSourceBytes {
		return nil, fmt.Errorf("%w: Image file is too large to process", core.ErrInvalid)
	}
	var buffer bytes.Buffer
	// Reserve space for the known file size plus ReadFrom's final EOF probe.
	// Keep the hard read limit even if the stored size is inaccurate.
	if storedSize > 0 {
		buffer.Grow(int(storedSize) + bytes.MinRead)
	}
	_, err := buffer.ReadFrom(io.LimitReader(reader, maxImageSourceBytes+1))
	source := buffer.Bytes()
	if err != nil {
		return nil, err
	}
	if len(source) > maxImageSourceBytes {
		return nil, fmt.Errorf("%w: Image file is too large to process", core.ErrInvalid)
	}
	return source, nil
}

// thumbnailGate bounds concurrent heavy image processing.
var thumbnailGate = make(chan struct{}, 4)

// Keep identical misses on one lane without retaining a lock per asset.
var thumbnailLanes = func() [128]chan struct{} {
	var lanes [128]chan struct{}
	for i := range lanes {
		lanes[i] = make(chan struct{}, 1)
	}
	return lanes
}()

func (s *AssetService) thumbnailVariant(ctx context.Context, access core.UserAccess, id int64, config core.ThumbnailConfig, variantIndex int, density float64) (string, string, io.ReadCloser, error) {
	return s.thumbnailRendition(ctx, access, id, config, variantIndex, density, nil)
}

// thumbnailRendition renders (or serves from the cache) one rendition;
// region pre-crops the source for an image editable crop and becomes
// part of the cache key.
func (s *AssetService) thumbnailRendition(ctx context.Context, access core.UserAccess, id int64, config core.ThumbnailConfig, variantIndex int, density float64, region *imaging.Region) (string, string, io.ReadCloser, error) {
	asset, err := s.Get(ctx, access, id)
	if err != nil {
		return "", "", nil, err
	}
	if asset == nil {
		return "", "", nil, core.ErrNotFound
	}
	return s.renderThumbnail(ctx, asset, config, variantIndex, density, region)
}

func (s *AssetService) renderThumbnail(ctx context.Context, asset *core.Asset, config core.ThumbnailConfig, variantIndex int, density float64, region *imaging.Region) (string, string, io.ReadCloser, error) {
	config, err := thumbnailVariantConfig(config, variantIndex)
	if err != nil {
		return "", "", nil, err
	}
	if density != 0 {
		if density != 1 && density != 2 {
			return "", "", nil, fmt.Errorf("%w: invalid thumbnail density", core.ErrInvalid)
		}
		config.HighResolution = density
	}
	if asset.Type != core.AssetTypeImage {
		return "", "", nil, fmt.Errorf("%w: only images have thumbnails", core.ErrConflict)
	}

	// editor-style auto format: webp when the encoder is available,
	// jpeg otherwise; the cache key carries the resolved extension.
	format := config.Format
	if format == core.ThumbnailFormatAuto {
		if imaging.WebpAvailable() {
			format = core.ThumbnailFormatWebp
		} else {
			format = core.ThumbnailFormatJpeg
		}
	}
	if format == core.ThumbnailFormatOriginal {
		switch asset.MimeType {
		case "image/jpeg":
			format = core.ThumbnailFormatJpeg
		case "image/png":
			format = core.ThumbnailFormatPng
		case "image/gif":
			format = core.ThumbnailFormatGif
		case "image/webp":
			format = core.ThumbnailFormatWebp
		case "image/tiff":
			format = core.ThumbnailFormatTiff
		default:
			return "", "", nil, fmt.Errorf("%w: unsupported original image format %q", core.ErrInvalid, asset.MimeType)
		}
	}
	if config.ForceICC && config.PreserveColor {
		return "", "", nil, fmt.Errorf("%w: ICC conversion and copying the source profile cannot be combined", core.ErrInvalid)
	}
	if config.HighResolution == 0 {
		config.HighResolution = 1
	}
	config = thumbnailRenderConfig(config)
	configJSON, err := json.Marshal(struct {
		Transformations   []core.ThumbnailTransform         `json:"transformations"`
		PipelineOnly      bool                              `json:"pipeline_only"`
		Responsive        []core.ThumbnailResponsiveVariant `json:"responsive"`
		PreserveColor     bool                              `json:"preserve_color"`
		ForceICC          bool                              `json:"force_icc"`
		PreserveMetadata  bool                              `json:"preserve_metadata"`
		UseCropbox        bool                              `json:"use_cropbox"`
		PreserveAnimation bool                              `json:"preserve_animation"`
		Downloadable      bool                              `json:"downloadable"`
		RasterizeSVG      bool                              `json:"rasterize_svg"`
	}{Transformations: config.Transformations, PipelineOnly: config.PipelineOnly != nil && *config.PipelineOnly, Responsive: config.Responsive,
		PreserveColor: config.PreserveColor, ForceICC: config.ForceICC,
		PreserveMetadata: config.PreserveMetadata, UseCropbox: config.UseCropbox,
		PreserveAnimation: config.PreserveAnimation, Downloadable: config.Downloadable,
		RasterizeSVG: config.RasterizeSVG})
	if err != nil {
		return "", "", nil, fmt.Errorf("encode thumbnail pipeline options: %w", err)
	}
	regionKey := ""
	if region != nil {
		if !region.Valid() {
			return "", "", nil, fmt.Errorf("%w: invalid crop region", core.ErrInvalid)
		}
		regionKey = fmt.Sprintf(":region=%g,%g,%g,%g", region.X, region.Y, region.W, region.H)
	}
	var logo *core.Asset
	if id := watermarkID(config.Transformations); id != 0 {
		logo, err = s.assets.Get(ctx, id)
		if err != nil {
			return "", "", nil, err
		}
		if !validLogo(logo) {
			return "", "", nil, fmt.Errorf("invalid watermark asset %d", id)
		}
		regionKey += ":watermark=" + logo.Checksum
	}
	fingerprint := sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%s:%s:%d:%g:%s:%s%s",
		config.Width, config.Height, config.Mode, format, config.Quality, config.HighResolution, thumbnailMetadataState(asset.Metadata), configJSON, regionKey)))
	cacheKey := fmt.Sprintf("thumbs/%d/%s/%s-%x.%s", asset.ID, config.Name, asset.Checksum, fingerprint, format)
	if reader, err := s.binary.Open(ctx, cacheKey); err == nil {
		return cacheKey, thumbnailMime(format), reader, nil
	}

	// Bound concurrent decodes: requests queue on the gate and re-check
	// the cache, so a thundering herd of cache misses generates once.
	lane := thumbnailLanes[(uint64(asset.ID)^uint64(fingerprint[0]))%uint64(len(thumbnailLanes))]
	select {
	case lane <- struct{}{}:
	case <-ctx.Done():
		return "", "", nil, ctx.Err()
	}
	defer func() { <-lane }()
	select {
	case thumbnailGate <- struct{}{}:
	case <-ctx.Done():
		return "", "", nil, ctx.Err()
	}
	defer func() { <-thumbnailGate }()
	if reader, err := s.binary.Open(ctx, cacheKey); err == nil {
		return cacheKey, thumbnailMime(format), reader, nil
	}

	var watermark image.Image
	if logo != nil {
		watermark, err = s.loadLogo(ctx, logo)
		if err != nil {
			return "", "", nil, err
		}
	}
	reader, err := s.binary.Open(ctx, asset.StorageKey)
	if err != nil {
		return "", "", nil, err
	}
	source, err := readImageSource(reader, asset.SizeBytes)
	if err != nil {
		_ = reader.Close()
		return "", "", nil, err
	}
	_ = reader.Close()

	focusX, focusY := focusFromMetadata(asset.Metadata)
	cropBox := core.ImageEditOperation{}
	if config.UseCropbox {
		cropBox, err = cropboxFromMetadata(asset.Metadata)
		if err != nil {
			return "", "", nil, err
		}
	}
	highResolution := config.HighResolution
	out, err := imaging.ProcessContext(ctx, source, imaging.Operation{
		// High resolution multiplies the target size (retina 2x …).
		Width:             int(float64(config.Width) * highResolution),
		Height:            int(float64(config.Height) * highResolution),
		FocusX:            focusX,
		FocusY:            focusY,
		Mode:              config.Mode,
		Transformations:   config.Transformations,
		WatermarkImage:    watermark,
		PipelineOnly:      config.PipelineOnly != nil && *config.PipelineOnly,
		HighResolution:    highResolution,
		Format:            format,
		Quality:           config.Quality,
		CropX:             cropBox.CropX,
		CropY:             cropBox.CropY,
		CropW:             cropBox.CropW,
		CropH:             cropBox.CropH,
		PreserveColor:     config.PreserveColor,
		ForceICC:          config.ForceICC,
		PreserveMetadata:  config.PreserveMetadata,
		UseCropbox:        config.UseCropbox,
		PreserveAnimation: config.PreserveAnimation,
		RasterizeSVG:      config.RasterizeSVG,
		Region:            regionOrZero(region),
	})
	if err != nil {
		return "", "", nil, err
	}
	if config.Name == "custom-download" {
		// Ad-hoc download variants are rendered on the fly and never
		// persisted: the caller-chosen parameter space is unbounded
		// and would fill shared storage without a quota.
		return "", thumbnailMime(format), io.NopCloser(bytes.NewReader(out)), nil
	}
	if err := s.binary.SaveKey(ctx, cacheKey, bytes.NewReader(out)); err != nil {
		return "", "", nil, err
	}
	return cacheKey, thumbnailMime(format), io.NopCloser(bytes.NewReader(out)), nil
}

func cropboxFromMetadata(metadata json.RawMessage) (core.ImageEditOperation, error) {
	var parsed struct {
		CropBox *struct {
			X      int `json:"x"`
			Y      int `json:"y"`
			Width  int `json:"width"`
			Height int `json:"height"`
		} `json:"crop_box"`
	}
	if err := json.Unmarshal(metadata, &parsed); err != nil {
		return core.ImageEditOperation{}, fmt.Errorf("decode asset crop box: %w", err)
	}
	if parsed.CropBox == nil {
		return core.ImageEditOperation{}, nil
	}
	box := parsed.CropBox
	if box.X < 0 || box.Y < 0 || box.Width < 1 || box.Height < 1 ||
		box.X > 8192 || box.Y > 8192 || box.Width > 8192 || box.Height > 8192 ||
		box.X+box.Width > 8192 || box.Y+box.Height > 8192 {
		return core.ImageEditOperation{}, fmt.Errorf("%w: invalid asset crop box", core.ErrInvalid)
	}
	return core.ImageEditOperation{CropX: box.X, CropY: box.Y, CropW: box.Width, CropH: box.Height}, nil
}

// thumbnailMime maps the resolved format to its content type.
func thumbnailMime(format string) string {
	switch format {
	case core.ThumbnailFormatPng:
		return "image/png"
	case core.ThumbnailFormatWebp:
		return "image/webp"
	case core.ThumbnailFormatGif:
		return "image/gif"
	case core.ThumbnailFormatTiff:
		return "image/tiff"
	case core.ThumbnailFormatAvif:
		return "image/avif"
	default:
		return "image/jpeg"
	}
}

// EditImage applies a crop/scale operation to an image and stores the
// result as a new asset version (the original stays in the history).
func (s *AssetService) EditImage(ctx context.Context, access core.UserAccess, userID int64, id int64, op core.ImageEditOperation) (core.Asset, error) {
	asset, err := s.Get(ctx, access, id)
	if err != nil {
		return core.Asset{}, err
	}
	if asset == nil {
		return core.Asset{}, core.ErrNotFound
	}
	if asset.Type != core.AssetTypeImage {
		return core.Asset{}, fmt.Errorf("%w: only images can be edited", core.ErrConflict)
	}
	if err := requireRight(access, core.ElementAsset, asset.Path, core.RightSave); err != nil {
		return core.Asset{}, err
	}
	if asset.Locked {
		return core.Asset{}, fmt.Errorf("%w: Asset is locked", core.ErrConflict)
	}

	reader, err := s.binary.Open(ctx, asset.StorageKey)
	if err != nil {
		return core.Asset{}, err
	}
	source, err := readImageSource(reader, asset.SizeBytes)
	if err != nil {
		_ = reader.Close()
		return core.Asset{}, err
	}
	_ = reader.Close()

	rotate := ((op.Rotate % 360) + 360) % 360
	if rotate%90 != 0 {
		return core.Asset{}, fmt.Errorf("%w: Rotation must be a multiple of 90 degrees", core.ErrInvalid)
	}
	// The edit keeps the file format (a JPEG stays a JPEG instead of
	// turning into a large PNG) and works on upright pixels: browsers
	// show the EXIF orientation, so the studio crop addresses it too.
	format, extension := editOutputFormat(asset.MimeType)
	orientation := imageOrientation(ctx, source)
	out, err := imaging.Process(source, imaging.Operation{
		Orientation: orientation,
		Rotate:      rotate,
		FlipH:       op.FlipH,
		FlipV:       op.FlipV,
		CropX:       op.CropX,
		CropY:       op.CropY,
		CropW:       op.CropW,
		CropH:       op.CropH,
		Width:       op.Width,
		Height:      op.Height,
		FocusX:      op.FocusX,
		FocusY:      op.FocusY,
		Format:      format,
		Quality:     92,
	})
	if err != nil {
		return core.Asset{}, err
	}
	decodedWidth, decodedHeight, err := imaging.DecodeDimensions(out)
	if err != nil {
		return core.Asset{}, err
	}
	width32, height32 := int32(decodedWidth), int32(decodedHeight)

	// The focus point follows the edit (rotation, mirroring, crop); a
	// focus outside the crop and the old crop box no longer apply.
	metadata := asset.Metadata
	if sourceWidth, sourceHeight, dimErr := imaging.DecodeDimensions(source); dimErr == nil {
		if orientation >= 5 {
			sourceWidth, sourceHeight = sourceHeight, sourceWidth
		}
		metadata = editedImageMetadata(asset.Metadata, op, rotate, sourceWidth, sourceHeight)
	}

	checksum, size, err := s.binary.Save(ctx, bytes.NewReader(out), extension)
	if err != nil {
		return core.Asset{}, err
	}
	storageKey := storageKeyFor(checksum, extension)
	updated, err := s.assets.UpdateFile(ctx, id, checksum, storageKey, size, &width32, &height32)
	if err != nil {
		return core.Asset{}, err
	}
	if string(metadata) != string(asset.Metadata) {
		if withMetadata, err := s.assets.UpdateMetadata(ctx, id, metadata); err == nil {
			updated = withMetadata
		}
	}
	if err := s.versions.InsertAssetVersion(ctx, id, s.nextVersion(ctx, id), "edit", checksum, storageKey, size, &width32, &height32, &userID, metadata); err != nil {
		return core.Asset{}, err
	}
	return updated, nil
}

// ThumbnailPublic renders a thumbnail for the public delivery. Assets
// have no publish workflow (v1) — thumbnails are public, the full
// content stays behind the session.
func (s *AssetService) ThumbnailPublic(ctx context.Context, id int64, config core.ThumbnailConfig) (string, io.ReadCloser, error) {
	return s.ThumbnailPublicVariant(ctx, id, config, -1)
}

func (s *AssetService) ThumbnailPublicVariant(ctx context.Context, id int64, config core.ThumbnailConfig, variantIndex int) (string, io.ReadCloser, error) {
	return s.ThumbnailPublicDensityVariant(ctx, id, config, variantIndex, 0)
}

// ThumbnailPublicDensityVariant overrides the configured density when it is
// nonzero, without changing the existing thumbnail URL's behaviour.
// Like OpenContentPublic it only serves images a published document
// references — draft-only assets stay behind the session (the studio
// preview uses the protected thumbnail endpoint instead).
func (s *AssetService) ThumbnailPublicDensityVariant(ctx context.Context, id int64, config core.ThumbnailConfig, variantIndex int, density float64) (string, io.ReadCloser, error) {
	return s.ThumbnailPublicRegion(ctx, id, config, variantIndex, density, nil, false)
}

// ThumbnailPublicRegion is ThumbnailPublicDensityVariant with an image
// editable crop (verified, signed region from the rendition URL); signed
// marks a request with a valid signed link (AssetLinkSigned).
func (s *AssetService) ThumbnailPublicRegion(ctx context.Context, id int64, config core.ThumbnailConfig, variantIndex int, density float64, region *imaging.Region, signed bool) (string, io.ReadCloser, error) {
	_, mime, reader, err := s.ThumbnailPublicRendition(ctx, id, config, variantIndex, density, region, signed)
	return mime, reader, err
}

// ThumbnailPublicRendition returns the authorized rendition with its storage key.
func (s *AssetService) ThumbnailPublicRendition(ctx context.Context, id int64, config core.ThumbnailConfig, variantIndex int, density float64, region *imaging.Region, signed bool) (string, string, io.ReadCloser, error) {
	asset, err := s.assets.Get(ctx, id)
	if err != nil {
		return "", "", nil, err
	}
	if asset == nil || asset.Type != core.AssetTypeImage {
		return "", "", nil, core.ErrNotFound
	}
	public, err := s.publiclyDeliverable(ctx, id, signed)
	if err != nil {
		return "", "", nil, err
	}
	if !public {
		return "", "", nil, core.ErrNotFound
	}
	return s.renderThumbnail(ctx, asset, config, variantIndex, density, region)
}

// focusFromMetadata reads the focus point (percent) from the
// metadata. Unset means "no focus point": (0, 0), which the
// imaging pipeline treats as no focus crop (center/fit rules
// still apply for explicit focus-mode configs). An explicitly
// stored 0 stays 0 for that axis; a missing axis defaults to
// the centre (50) only when the other axis is set.
func focusFromMetadata(metadata json.RawMessage) (float64, float64) {
	if len(metadata) == 0 {
		return 0, 0
	}
	var parsed struct {
		FocusX *float64 `json:"focus_x"`
		FocusY *float64 `json:"focus_y"`
	}
	if err := json.Unmarshal(metadata, &parsed); err != nil {
		return 0, 0
	}
	if parsed.FocusX == nil && parsed.FocusY == nil {
		return 0, 0
	}
	x, y := 50.0, 50.0
	if parsed.FocusX != nil {
		x = *parsed.FocusX
	}
	if parsed.FocusY != nil {
		y = *parsed.FocusY
	}
	return x, y
}

// thumbnailMetadataState is the part of the asset metadata that shapes
// a rendition: focus point and crop box. Only it enters the cache key
// and the pregeneration state, so editing title, alt text or custom
// metadata keeps the renditions, while moving or removing the focus
// point renders them anew (and drops the old ones).
func thumbnailMetadataState(metadata json.RawMessage) string {
	if len(metadata) == 0 {
		return ""
	}
	var parsed struct {
		FocusX  *float64        `json:"focus_x"`
		FocusY  *float64        `json:"focus_y"`
		CropBox json.RawMessage `json:"crop_box"`
	}
	if err := json.Unmarshal(metadata, &parsed); err != nil {
		return ""
	}
	if parsed.FocusX == nil && parsed.FocusY == nil && len(parsed.CropBox) == 0 {
		return ""
	}
	encoded, err := json.Marshal(parsed)
	if err != nil {
		return ""
	}
	return string(encoded)
}

// AutomaticThumbnailDensity advertises 1x/2x only for standard-density
// output. An explicit multiplier on a responsive variant wins over its base.
func AutomaticThumbnailDensity(config core.ThumbnailConfig, index int, asset core.Asset) bool {
	effective, err := thumbnailVariantConfig(config, index)
	if err != nil || effective.HighResolution != 0 && effective.HighResolution != 1 {
		return false
	}
	return ThumbnailDensitySafe(effective, -1, asset, 2)
}
