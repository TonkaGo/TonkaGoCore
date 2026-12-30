package service

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

type videoStoreStub struct {
	inserted  *core.VideoThumbnailConfig
	rendition *core.VideoRendition
	upserts   []core.VideoRendition
}

func (s *videoStoreStub) List(context.Context) ([]core.VideoThumbnailConfig, error) {
	return nil, nil
}
func (s *videoStoreStub) GetByName(_ context.Context, name string) (*core.VideoThumbnailConfig, error) {
	if s.inserted != nil && s.inserted.Name == name {
		return s.inserted, nil
	}
	return nil, nil
}
func (s *videoStoreStub) GetByID(context.Context, int64) (*core.VideoThumbnailConfig, error) {
	return s.inserted, nil
}
func (s *videoStoreStub) Insert(_ context.Context, config core.VideoThumbnailConfig) (core.VideoThumbnailConfig, error) {
	s.inserted = &config
	return config, nil
}
func (s *videoStoreStub) Update(_ context.Context, config core.VideoThumbnailConfig) (core.VideoThumbnailConfig, error) {
	return config, nil
}
func (s *videoStoreStub) Delete(context.Context, int64) error { return nil }
func (s *videoStoreStub) UpsertRendition(_ context.Context, rendition core.VideoRendition) (core.VideoRendition, error) {
	s.upserts = append(s.upserts, rendition)
	return rendition, nil
}
func (s *videoStoreStub) ClaimRendition(_ context.Context, rendition core.VideoRendition, _ bool) (bool, error) {
	if s.rendition != nil && s.rendition.Variant == rendition.Variant {
		return false, nil
	}
	rendition.Status = core.VideoRenditionQueued
	s.upserts = append(s.upserts, rendition)
	return true, nil
}
func (s *videoStoreStub) GetRendition(context.Context, int64, string, int) (*core.VideoRendition, error) {
	return s.rendition, nil
}
func (s *videoStoreStub) ListRenditions(context.Context, int64, string) ([]core.VideoRendition, error) {
	if s.rendition != nil {
		return []core.VideoRendition{*s.rendition}, nil
	}
	return nil, nil
}
func (s *videoStoreStub) UpdateRenditionStatus(context.Context, int64, string, int, string, string, string, string, string, int64, int, int) error {
	return nil
}
func (s *videoStoreStub) IncrementRenditionAttempts(context.Context, int64, string, int) error {
	return nil
}

func (s *videoStoreStub) DeleteRenditionsForAsset(context.Context, int64) error { return nil }

type videoBinaryStub struct {
	data map[string]string
}

func (s *videoBinaryStub) SaveKey(_ context.Context, key string, r io.Reader) error {
	if s.data == nil {
		s.data = map[string]string{}
	}
	b, _ := io.ReadAll(r)
	s.data[key] = string(b)
	return nil
}
func (s *videoBinaryStub) SaveKeyWithChecksum(_ context.Context, key string, r io.Reader) (string, int64, error) {
	if s.data == nil {
		s.data = map[string]string{}
	}
	b, _ := io.ReadAll(r)
	s.data[key] = string(b)
	return "abc", int64(len(b)), nil
}
func (s *videoBinaryStub) DeletePrefix(_ context.Context, _ string) error { return nil }
func (s *videoBinaryStub) Open(_ context.Context, key string) (io.ReadCloser, error) {
	if v, ok := s.data[key]; ok {
		return io.NopCloser(strings.NewReader(v)), nil
	}
	return nil, core.ErrNotFound
}

type videoAssetStub struct{ asset *core.Asset }

func (s *videoAssetStub) Get(context.Context, int64) (*core.Asset, error) { return s.asset, nil }

func testVideoService(store *videoStoreStub) *VideoThumbnailService {
	assets := &videoAssetStub{asset: &core.Asset{ID: 5, Type: core.AssetTypeVideo, Path: "/video.mp4", MimeType: "video/mp4", StorageKey: "src.mp4", Checksum: "sum"}}
	return NewVideoThumbnailService(store, &videoBinaryStub{data: map[string]string{"src.mp4": "fake"}}, assets, nil, "")
}

func TestOpenPosterAutoEnqueuesWhenMissing(t *testing.T) {
	store := &videoStoreStub{inserted: &core.VideoThumbnailConfig{Name: "hero", Width: 1280, Height: 720}}
	svc := testVideoService(store)
	// No rendition row: delivery fails but the background render is
	// triggered automatically (queued row + local worker pick-up).
	if _, _, err := svc.OpenPoster(context.Background(), core.UserAccess{IsAdmin: true}, 5, "hero", -1); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if len(store.upserts) != 1 || store.upserts[0].Status != core.VideoRenditionQueued || store.upserts[0].Variant != -1 {
		t.Fatalf("upserts = %+v, want one queued base rendition", store.upserts)
	}
}

func TestOpenPosterDoesNotEnqueueWhenDone(t *testing.T) {
	store := &videoStoreStub{
		inserted: &core.VideoThumbnailConfig{Name: "hero", Width: 1280, Height: 720},
		rendition: &core.VideoRendition{
			AssetID: 5, ConfigName: "hero", Variant: -1,
			Status: core.VideoRenditionDone, StorageKey: "v.mp4", PosterKey: "p.jpg",
		},
	}
	svc := testVideoService(store)
	svc.binary.(*videoBinaryStub).data["p.jpg"] = "poster-bytes"
	mime, reader, err := svc.OpenPoster(context.Background(), core.UserAccess{IsAdmin: true}, 5, "hero", -1)
	if err != nil || mime != "image/jpeg" || reader == nil {
		t.Fatalf("mime=%q reader=%v err=%v", mime, reader != nil, err)
	}
	if len(store.upserts) != 0 {
		t.Fatalf("upserts = %+v, want none for a done rendition", store.upserts)
	}
}

func TestEnsureQueuedKeepsDoneVariant(t *testing.T) {
	// A done base rendition must not be reset to queued when a
	// *different* variant is missing payload.
	store := &videoStoreStub{
		inserted: &core.VideoThumbnailConfig{Name: "hero", Width: 1280, Height: 720},
		rendition: &core.VideoRendition{
			AssetID: 5, ConfigName: "hero", Variant: -1,
			Status: core.VideoRenditionDone, StorageKey: "v.mp4", PosterKey: "p.jpg",
		},
	}
	svc := testVideoService(store)
	asset := &core.Asset{ID: 5, Type: core.AssetTypeVideo, Path: "/video.mp4", MimeType: "video/mp4"}
	svc.ensureQueued(context.Background(), core.UserAccess{IsAdmin: true}, 0, asset, "hero", 0)
	for _, upsert := range store.upserts {
		if upsert.Variant == -1 {
			t.Fatalf("done base variant was re-queued: %+v", upsert)
		}
	}
}

func TestVideoConfigCreateRequiresPermission(t *testing.T) {
	svc := testVideoService(&videoStoreStub{})
	config := core.VideoThumbnailConfig{Name: "hero", Width: 1280, Height: 720}
	if _, err := svc.Create(context.Background(), core.UserAccess{}, config); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("anonymous create err = %v, want forbidden", err)
	}
	if _, err := svc.Create(context.Background(), core.UserAccess{IsAdmin: true}, config); err != nil {
		t.Fatalf("admin create err = %v", err)
	}
}

func TestVideoConfigValidation(t *testing.T) {
	valid := core.VideoThumbnailConfig{Name: "hero", Width: 1280, Height: 720, Mode: core.VideoThumbnailModeFit, Format: core.VideoFormatAuto, Quality: 82, PosterFormat: core.ThumbnailFormatJpeg, FrameTime: 1}
	if err := validateVideoThumbnailConfig(valid, true); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	invalid := []core.VideoThumbnailConfig{
		{Name: "x", Width: 9999, Height: 720},
		{Name: "x", Width: 1280, Height: 720, Format: "mkv"},
		{Name: "x", Width: 1280, Height: 720, Quality: 101},
		{Name: "x", Width: 1280, Height: 720, Mode: "bogus"},
		{Name: "x", Width: 1280, Height: 720, ResponsiveVariants: []core.VideoResponsiveVariant{{Media: "bogus", Width: 480, Height: 270}}},
		{Name: "x", Width: 1280, Height: 720, ResponsiveVariants: []core.VideoResponsiveVariant{
			{Media: "(max-width: 600px)", Width: 480, Height: 270},
			{Media: "(max-width: 600px)", Width: 320, Height: 180},
		}},
	}
	for i, config := range invalid {
		if err := validateVideoThumbnailConfig(config, true); err == nil {
			t.Fatalf("invalid config %d accepted: %+v", i, config)
		}
	}
}

func TestVideoSpecsExpansion(t *testing.T) {
	config := core.VideoThumbnailConfig{
		Name: "hero", Width: 1280, Height: 720, Mode: core.VideoThumbnailModeFit,
		Format: core.VideoFormatAuto, Quality: 82, FrameTime: 2, PosterFormat: core.ThumbnailFormatWebp,
		Responsive: true,
		ResponsiveVariants: []core.VideoResponsiveVariant{
			{Media: "(max-width: 600px)", Width: 480, Height: 270, Format: core.VideoFormatWebM, Quality: 70},
			{Media: "(max-width: 900px)", Width: 720, Height: 405},
		},
	}
	specs := specsFor(config)
	if len(specs) != 3 {
		t.Fatalf("specs = %d, want 3", len(specs))
	}
	if specs[0].variant != -1 || specs[0].posterFormat != core.ThumbnailFormatWebp {
		t.Fatalf("base spec wrong: %+v", specs[0])
	}
	if specs[1].variant != 0 || specs[1].format != core.VideoFormatWebM || specs[1].quality != 70 {
		t.Fatalf("variant 0 wrong: %+v", specs[1])
	}
	if specs[2].format != core.VideoFormatAuto || specs[2].quality != 82 {
		t.Fatalf("variant 1 should inherit: %+v", specs[2])
	}
	if got := resolveVideoFormat("auto", "video/webm"); got != core.VideoFormatMP4 {
		t.Fatalf("auto format = %q, want mp4", got)
	}
}
