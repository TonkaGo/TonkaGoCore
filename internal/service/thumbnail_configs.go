package service

import (
	"context"
	"regexp"
	"strings"
	"unicode"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// ThumbnailConfigStore is the persistence the thumbnail config service
// needs.
type ThumbnailConfigStore interface {
	List(ctx context.Context) ([]core.ThumbnailConfig, error)
	GetByName(ctx context.Context, name string) (*core.ThumbnailConfig, error)
	Insert(ctx context.Context, config core.ThumbnailConfig) (core.ThumbnailConfig, error)
	Update(ctx context.Context, config core.ThumbnailConfig) (core.ThumbnailConfig, error)
	Delete(ctx context.Context, id int64) error
}

// ThumbnailConfigService manages the thumbnail sizes (Verwaltung).
// Reads are open to logged in users (the delivery needs them); writes
// require settings.manage.
type ThumbnailConfigService struct {
	store  ThumbnailConfigStore
	assets *AssetService
}

func NewThumbnailConfigService(store ThumbnailConfigStore) *ThumbnailConfigService {
	return &ThumbnailConfigService{store: store}
}

// SetWatermarkAssets enables selection of image assets with the editor's view rights.
func (s *ThumbnailConfigService) SetWatermarkAssets(assets *AssetService) { s.assets = assets }

// List returns all configs ordered by name.
func (s *ThumbnailConfigService) List(ctx context.Context) ([]core.ThumbnailConfig, error) {
	return s.store.List(ctx)
}

// GetByName returns nil when the config does not exist.
func (s *ThumbnailConfigService) GetByName(ctx context.Context, name string) (*core.ThumbnailConfig, error) {
	return s.store.GetByName(ctx, name)
}

// Create validates and stores a config.
func (s *ThumbnailConfigService) Create(ctx context.Context, access core.UserAccess, config core.ThumbnailConfig) (core.ThumbnailConfig, error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.ThumbnailConfig{}, core.ErrForbidden
	}
	if err := validateThumbnailConfig(config, true); err != nil {
		return core.ThumbnailConfig{}, err
	}
	if err := s.validateWatermarkAssets(ctx, access, config); err != nil {
		return core.ThumbnailConfig{}, err
	}
	return s.store.Insert(ctx, config)
}

// Update replaces a config.
func (s *ThumbnailConfigService) Update(ctx context.Context, access core.UserAccess, config core.ThumbnailConfig) (core.ThumbnailConfig, error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.ThumbnailConfig{}, core.ErrForbidden
	}
	if err := validateThumbnailConfig(config, false); err != nil {
		return core.ThumbnailConfig{}, err
	}
	if err := s.validateWatermarkAssets(ctx, access, config); err != nil {
		return core.ThumbnailConfig{}, err
	}
	return s.store.Update(ctx, config)
}

// Delete removes a config.
func (s *ThumbnailConfigService) Delete(ctx context.Context, access core.UserAccess, id int64) error {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.ErrForbidden
	}
	return s.store.Delete(ctx, id)
}

func validateThumbnailConfig(config core.ThumbnailConfig, requireName bool) error {
	fields := map[string][]string{}
	if requireName && config.Name == "" {
		fields["name"] = []string{"required"}
	}
	pipelineOnly := config.PipelineOnly != nil && *config.PipelineOnly
	if config.Width < 1 || config.Height < 1 || config.Width > 8192 || config.Height > 8192 ||
		(!pipelineOnly && float64(config.Width)*float64(config.Height)*max(config.HighResolution, 1)*max(config.HighResolution, 1) > 64_000_000) {
		fields["width"] = []string{"invalid"}
		fields["height"] = []string{"invalid"}
	}
	if config.Mode != core.ThumbnailModeFocus && config.Mode != core.ThumbnailModeFit && config.Mode != core.ThumbnailModeStretch {
		fields["mode"] = []string{"invalid"}
	}
	if !validThumbnailFormat(config.Format) {
		fields["format"] = []string{"invalid"}
	}
	if config.Quality < 1 || config.Quality > 100 {
		fields["quality"] = []string{"invalid"}
	}
	if config.ForceICC && config.PreserveColor {
		fields["force_icc"] = []string{"incompatible_with_preserve_color"}
		fields["preserve_color"] = []string{"incompatible_with_force_icc"}
	}
	if !validThumbnailHighResolution(config.HighResolution) {
		fields["high_resolution"] = []string{"invalid"}
	}
	if len(config.Transformations) > 32 {
		fields["transformations"] = []string{"too_many"}
	}
	if len(config.Responsive) > 10 {
		fields["responsive"] = []string{"too_many"}
	}
	mediaQueries := make(map[string]struct{}, len(config.Responsive))
	for _, variant := range config.Responsive {
		if _, exists := mediaQueries[variant.Media]; exists {
			fields["responsive"] = []string{"duplicate_media_query"}
			break
		}
		mediaQueries[variant.Media] = struct{}{}
		highResolution := config.HighResolution
		if highResolution == 0 {
			highResolution = 1
		}
		if variant.Options != nil && variant.Options.HighResolution != 0 {
			highResolution = variant.Options.HighResolution
		}
		if !thumbnailMediaQuery.MatchString(variant.Media) ||
			variant.Width < 1 || variant.Height < 1 ||
			variant.Width > 8192 || variant.Height > 8192 ||
			(!pipelineOnly && float64(variant.Width)*float64(variant.Height)*max(highResolution, 1)*max(highResolution, 1) > 64_000_000) {
			fields["responsive"] = []string{"invalid"}
			break
		}
		if variant.Options == nil {
			continue
		}
		options := variant.Options
		if options.Mode != "" && options.Mode != core.ThumbnailModeFocus &&
			options.Mode != core.ThumbnailModeFit && options.Mode != core.ThumbnailModeStretch {
			fields["responsive"] = []string{"invalid_options"}
			break
		}
		if options.Format != "" && !validThumbnailFormat(options.Format) {
			fields["responsive"] = []string{"invalid_options"}
			break
		}
		if options.Quality < 0 || (options.Quality != 0 && (options.Quality < 1 || options.Quality > 100)) {
			fields["responsive"] = []string{"invalid_options"}
			break
		}
		if options.HighResolution != 0 && !validThumbnailHighResolution(options.HighResolution) {
			fields["responsive"] = []string{"invalid_options"}
			break
		}
		preserveColor := config.PreserveColor
		forceICC := config.ForceICC
		if options.PreserveColor != nil {
			preserveColor = *options.PreserveColor
		}
		if options.ForceICC != nil {
			forceICC = *options.ForceICC
		}
		if forceICC && preserveColor {
			fields["responsive"] = []string{"incompatible_color_options"}
			break
		}
		if options.Transformations != nil &&
			(len(*options.Transformations) > 32 || !validThumbnailTransformations(*options.Transformations)) {
			fields["responsive"] = []string{"invalid_transformations"}
			break
		}
	}
	if !validThumbnailTransformations(config.Transformations) {
		fields["transformations"] = []string{"invalid"}
	}
	if len(fields) > 0 {
		return &ValidationError{Message: "Invalid thumbnail configuration.", Fields: fields}
	}
	return nil
}

func validThumbnailFormat(format string) bool {
	switch format {
	case core.ThumbnailFormatJpeg, core.ThumbnailFormatPng, core.ThumbnailFormatWebp, core.ThumbnailFormatAuto,
		core.ThumbnailFormatGif, core.ThumbnailFormatTiff, core.ThumbnailFormatAvif, core.ThumbnailFormatOriginal:
		return true
	default:
		return false
	}
}

func validThumbnailHighResolution(value float64) bool {
	switch value {
	case 0, 0.5, 1, 1.5, 2, 3:
		return true
	default:
		return false
	}
}

func validThumbnailTransformations(transformations []core.ThumbnailTransform) bool {
	for i, step := range transformations {
		if step.Width < 0 || step.Height < 0 || step.Width > 8192 || step.Height > 8192 ||
			step.X < 0 || step.Y < 0 || step.X > 8192 || step.Y > 8192 {
			return false
		}
		switch step.Type {
		case "cover", "resize", "contain", "crop":
			if step.Width == 0 || step.Height == 0 {
				return false
			}
		case "scale_width":
			if step.Width == 0 {
				return false
			}
		case "scale_height":
			if step.Height == 0 {
				return false
			}
		case "watermark":
			if i != len(transformations)-1 || step.Opacity < 1 || step.Opacity > 100 || step.Margin < 0 || step.Margin > 2048 || step.Size < 1 {
				return false
			}
			switch step.Position {
			case "top-left", "top-right", "bottom-left", "bottom-right", "center":
			default:
				return false
			}
			if step.AssetID != 0 {
				if step.AssetID < 1 || step.Text != "" || step.Size > 4096 {
					return false
				}
			} else if strings.TrimSpace(step.Text) == "" || len([]rune(step.Text)) > 128 || strings.IndexFunc(step.Text, unicode.IsControl) >= 0 || step.Size > 128 {
				return false
			}
		case "trim", "sepia", "grayscale", "sharpen":
		default:
			return false
		}
	}
	return true
}

var thumbnailMediaQuery = regexp.MustCompile(`^\((max|min)-width:\s*[0-9]{1,5}(px|em|rem)\)$`)
