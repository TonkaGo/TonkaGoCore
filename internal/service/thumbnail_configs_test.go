package service

import (
	"context"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

type thumbnailConfigTestStore struct {
	updated core.ThumbnailConfig
}

func (s *thumbnailConfigTestStore) List(context.Context) ([]core.ThumbnailConfig, error) {
	return nil, nil
}
func (s *thumbnailConfigTestStore) GetByName(context.Context, string) (*core.ThumbnailConfig, error) {
	return nil, nil
}
func (s *thumbnailConfigTestStore) Insert(_ context.Context, config core.ThumbnailConfig) (core.ThumbnailConfig, error) {
	return config, nil
}
func (s *thumbnailConfigTestStore) Update(_ context.Context, config core.ThumbnailConfig) (core.ThumbnailConfig, error) {
	s.updated = config
	return config, nil
}
func (s *thumbnailConfigTestStore) Delete(context.Context, int64) error {
	return nil
}

func TestThumbnailUpdateDoesNotRequireName(t *testing.T) {
	config := core.ThumbnailConfig{
		ID: 1, Width: 400, Height: 300, Mode: core.ThumbnailModeFocus,
		Format: core.ThumbnailFormatJpeg, Quality: 82,
	}

	store := &thumbnailConfigTestStore{}
	service := NewThumbnailConfigService(store)
	access := core.UserAccess{IsAdmin: true}
	if _, err := service.Update(context.Background(), access, config); err != nil {
		t.Fatalf("update rejected valid configuration: %v", err)
	}
	if store.updated.ID != config.ID {
		t.Fatal("configuration was not passed to storage")
	}
	if _, err := service.Create(context.Background(), access, config); err == nil {
		t.Fatal("creation accepted a missing name")
	}
}

func TestThumbnailRejectsUnsafeDimensionsAndQuality(t *testing.T) {
	base := core.ThumbnailConfig{Name: "test", Width: 400, Height: 300, Mode: core.ThumbnailModeFit, Format: core.ThumbnailFormatPng, Quality: 82}
	for _, invalid := range []core.ThumbnailConfig{
		{Name: base.Name, Width: 8192, Height: 8192, Mode: base.Mode, Format: base.Format, Quality: base.Quality},
		{Name: base.Name, Width: base.Width, Height: base.Height, Mode: base.Mode, Format: base.Format, Quality: 101},
	} {
		if err := validateThumbnailConfig(invalid, true); err == nil {
			t.Fatalf("accepted unsafe configuration: %+v", invalid)
		}
	}
}
