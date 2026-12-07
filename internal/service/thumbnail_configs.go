package service

import (
	"context"

	"github.com/tonkago/tonkago/internal/core"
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
	store ThumbnailConfigStore
}

func NewThumbnailConfigService(store ThumbnailConfigStore) *ThumbnailConfigService {
	return &ThumbnailConfigService{store: store}
}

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
	if err := validateThumbnailConfig(config); err != nil {
		return core.ThumbnailConfig{}, err
	}
	return s.store.Insert(ctx, config)
}

// Update replaces a config.
func (s *ThumbnailConfigService) Update(ctx context.Context, access core.UserAccess, config core.ThumbnailConfig) (core.ThumbnailConfig, error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.ThumbnailConfig{}, core.ErrForbidden
	}
	if err := validateThumbnailConfig(config); err != nil {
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

func validateThumbnailConfig(config core.ThumbnailConfig) error {
	fields := map[string][]string{}
	if config.Name == "" {
		fields["name"] = []string{"required"}
	}
	if config.Width < 1 || config.Height < 1 {
		fields["width"] = []string{"invalid"}
		fields["height"] = []string{"invalid"}
	}
	if config.Mode != core.ThumbnailModeFocus && config.Mode != core.ThumbnailModeFit && config.Mode != core.ThumbnailModeStretch {
		fields["mode"] = []string{"invalid"}
	}
	switch config.Format {
	case core.ThumbnailFormatJpeg, core.ThumbnailFormatPng, core.ThumbnailFormatWebp, core.ThumbnailFormatAuto:
	default:
		fields["format"] = []string{"invalid"}
	}
	if config.Quality < 1 || config.Quality > 100 {
		config.Quality = 82
	}
	switch config.HighResolution {
	case 0, 1, 0.5, 1.5, 2, 3:
		// 0 is the unset default from old rows; it means 1x.
	default:
		fields["high_resolution"] = []string{"invalid"}
	}
	if len(fields) > 0 {
		return &ValidationError{Message: "Ungültige Thumbnail-Konfiguration.", Fields: fields}
	}
	return nil
}
