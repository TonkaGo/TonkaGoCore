package service_test

// Regression test for the thumbnail cache (Phase 3): the generated
// thumbnail must be stored under its logical cache key and be served on
// the second request (ARCHITECTURE.md §8).

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/storage"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestThumbnailDensitySafe(t *testing.T) {
	width, height := int32(6000), int32(4000)
	asset := core.Asset{Width: &width, Height: &height}
	config := core.ThumbnailConfig{Width: 800, Height: 600}
	if !service.ThumbnailDensitySafe(config, -1, asset, 2) {
		t.Fatal("normal target should permit 2x")
	}
	pipelineOnly := true
	config.PipelineOnly = &pipelineOnly
	if service.ThumbnailDensitySafe(config, -1, asset, 2) {
		t.Fatal("empty pipeline must use original size for the density limit")
	}
	config.PipelineOnly = nil
	config.Transformations = []core.ThumbnailTransform{{Type: "grayscale"}}
	if service.ThumbnailDensitySafe(config, -1, asset, 2) {
		t.Fatal("large original without resizing must not expose an invalid 2x")
	}
	config.Transformations = []core.ThumbnailTransform{{Type: "scale_width", Width: 800}}
	if !service.ThumbnailDensitySafe(config, -1, asset, 2) {
		t.Fatal("scaled output should permit 2x")
	}
	config.Transformations = []core.ThumbnailTransform{{Type: "trim"}, {Type: "scale_width", Width: 800}}
	if service.ThumbnailDensitySafe(config, -1, asset, 2) {
		t.Fatal("content-dependent trim must use a conservative bound")
	}
	config.Transformations = append(config.Transformations, core.ThumbnailTransform{Type: "resize", Width: 800, Height: 600})
	if !service.ThumbnailDensitySafe(config, -1, asset, 2) {
		t.Fatal("fixed resize should restore a known bound")
	}
}

type thumbnailReadCounter struct {
	*storage.Local
	original string
	reads    atomic.Int32
}

func (c *thumbnailReadCounter) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	if key == c.original {
		c.reads.Add(1)
	}
	return c.Local.Open(ctx, key)
}

func TestThumbnailCacheIsReadable(t *testing.T) {
	db := dbtest.New(t)
	binaryStore, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	assets := service.NewAssetService(store.NewAssets(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), binaryStore)

	// Assets carry a created_by FK, so a real user is needed.
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}

	// A small decodable PNG so imaging can process it.
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 120, B: 60, A: 255})
		}
	}
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}

	uploaded, err := assets.Upload(db.Ctx, adminAccess(), user.ID, nil, "test.png", bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}

	variantTransforms := []core.ThumbnailTransform{
		{Type: "resize", Width: 2, Height: 3},
		{Type: "grayscale"},
	}
	config := core.ThumbnailConfig{
		ID:      1,
		Name:    "thumb",
		Width:   4,
		Height:  4,
		Mode:    "focus",
		Format:  "jpeg",
		Quality: 82,
		Transformations: []core.ThumbnailTransform{
			{Type: "sepia"},
		},
		Responsive: []core.ThumbnailResponsiveVariant{
			{
				Media: "(max-width: 600px)", Width: 2, Height: 3,
				Options: &core.ThumbnailResponsiveOptions{
					Format: "png", HighResolution: 2, Transformations: &variantTransforms,
				},
			},
		},
	}

	counter := &thumbnailReadCounter{Local: binaryStore, original: uploaded.StorageKey}
	concurrent := service.NewAssetService(store.NewAssets(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), counter)
	preset := config
	preset.Name = "parallel"
	var group sync.WaitGroup
	start := make(chan struct{})
	for range 12 {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			_, _, reader, err := concurrent.Thumbnail(db.Ctx, adminAccess(), uploaded.ID, preset)
			if err != nil {
				t.Error(err)
				return
			}
			if _, err = readAll(reader); err != nil {
				t.Error(err)
			}
		}()
	}
	close(start)
	group.Wait()
	if count := counter.reads.Load(); count != 1 {
		t.Fatalf("expected one source decode for 12 concurrent requests, got %d", count)
	}

	// The base and an equal responsive size must share one file, even
	// when cloning an empty list turns it into a nil slice.
	equal := config
	equal.Name = "identical"
	equal.Transformations = []core.ThumbnailTransform{}
	equal.Responsive = []core.ThumbnailResponsiveVariant{{Width: equal.Width, Height: equal.Height}}
	baseKey, _, baseReader, err := concurrent.Thumbnail(db.Ctx, adminAccess(), uploaded.ID, equal)
	if err != nil {
		t.Fatal(err)
	}
	_ = baseReader.Close()
	reads := counter.reads.Load()
	sameKey, _, sameReader, err := concurrent.ThumbnailVariant(db.Ctx, adminAccess(), uploaded.ID, equal, 0)
	if err != nil {
		t.Fatal(err)
	}
	_ = sameReader.Close()
	if baseKey != sameKey || counter.reads.Load() != reads {
		t.Fatal("identical responsive size generated twice")
	}

	// First call renders and caches; the bug used to 404 right here
	// because the cache was written under a checksum key but read under
	// the logical key.
	key, mimeType, reader, err := assets.Thumbnail(db.Ctx, adminAccess(), uploaded.ID, config)
	if err != nil {
		t.Fatalf("thumbnail first render: %v", err)
	}
	if mimeType != "image/jpeg" {
		t.Fatalf("mime = %s", mimeType)
	}
	content, err := readAll(reader)
	if err != nil {
		t.Fatalf("read thumb: %v", err)
	}
	if len(content) == 0 || !bytes.Contains(content, []byte{0xff, 0xd8}) {
		t.Fatalf("content is not a jpeg (len=%d)", len(content))
	}

	// The cached copy must be served without re-rendering from the
	// original: the storage now holds the logical key.
	if exists, err := binaryStore.Exists(db.Ctx, key); err != nil || !exists {
		t.Fatalf("cached key %q missing: %v", key, err)
	}
	_, _, cached, err := assets.Thumbnail(db.Ctx, adminAccess(), uploaded.ID, config)
	if err != nil {
		t.Fatalf("thumbnail cached: %v", err)
	}
	cachedContent, err := readAll(cached)
	if err != nil {
		t.Fatalf("read cached thumb: %v", err)
	}
	if !bytes.Equal(content, cachedContent) {
		t.Fatal("cached thumbnail differs from the rendered one")
	}
	variantKey, variantMime, variantReader, err := assets.ThumbnailVariant(db.Ctx, adminAccess(), uploaded.ID, config, 0)
	if err != nil {
		t.Fatalf("responsive thumbnail: %v", err)
	}
	if variantMime != "image/png" {
		t.Fatalf("responsive MIME = %s; want image/png", variantMime)
	}
	variantContent, err := readAll(variantReader)
	if err != nil {
		t.Fatal(err)
	}
	variantConfig, _, err := image.DecodeConfig(bytes.NewReader(variantContent))
	if err != nil || variantConfig.Width != 4 || variantConfig.Height != 6 || variantKey == key {
		t.Fatalf("responsive variant dimensions/cache key: %+v %v", variantConfig, err)
	}
	variantImage, _, err := image.Decode(bytes.NewReader(variantContent))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := variantImage.At(0, 0).RGBA()
	if r != g || g != b {
		t.Fatalf("responsive transformation was not overridden to grayscale: %d %d %d", r, g, b)
	}
	if _, _, _, err := assets.ThumbnailVariant(db.Ctx, adminAccess(), uploaded.ID, config, 1); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("invalid variant error = %v", err)
	}

	other := config
	other.Name = "unchanged"
	if err := assets.PregenerateAssetThumbnails(db.Ctx, uploaded.ID, []core.ThumbnailConfig{config, other}); err != nil {
		t.Fatal(err)
	}
	before := counter.reads.Load()
	config.Downloadable = true
	config.Responsive[0].Options.Downloadable = &config.Downloadable
	if err := concurrent.PregenerateAssetThumbnails(db.Ctx, uploaded.ID, []core.ThumbnailConfig{config, other}); err != nil {
		t.Fatal(err)
	}
	if counter.reads.Load() != before || config.Responsive[0].Options.Downloadable == nil {
		t.Fatal("download change regenerated thumbnails or modified the shared options")
	}
	// An extra crop under the unrelated config must survive.
	sentinel := "thumbs/" + strconv.FormatInt(uploaded.ID, 10) + "/unchanged/crop.png"
	if err := binaryStore.SaveKey(db.Ctx, sentinel, bytes.NewReader(content)); err != nil {
		t.Fatal(err)
	}
	config.Width = 2
	config.Transformations = nil
	if err := assets.PregenerateAssetThumbnails(db.Ctx, uploaded.ID, []core.ThumbnailConfig{other, config}); err != nil {
		t.Fatal(err)
	}
	if ok, err := binaryStore.Exists(db.Ctx, sentinel); err != nil || !ok {
		t.Fatal("unrelated rendition removed", err)
	}
	if ok, err := binaryStore.Exists(db.Ctx, key); err != nil || ok {
		t.Fatal("old thumbnail not removed", err)
	}
	if err := assets.PregenerateAssetThumbnails(db.Ctx, uploaded.ID, []core.ThumbnailConfig{config}); err != nil {
		t.Fatal(err)
	}
	if ok, err := binaryStore.Exists(db.Ctx, sentinel); err != nil || ok {
		t.Fatal("removed config still cached", err)
	}
	changedKey, _, changedReader, err := assets.Thumbnail(db.Ctx, adminAccess(), uploaded.ID, config)
	if err != nil {
		t.Fatalf("changed thumbnail: %v", err)
	}
	changedContent, err := readAll(changedReader)
	if err != nil {
		t.Fatal(err)
	}
	if changedKey == key || bytes.Equal(content, changedContent) {
		t.Fatal("changed configuration reused the previous thumbnail")
	}
	pipelineOnly := true
	config.PipelineOnly = &pipelineOnly
	originalKey, _, originalReader, err := assets.Thumbnail(db.Ctx, adminAccess(), uploaded.ID, config)
	if err != nil {
		t.Fatalf("empty pipeline thumbnail: %v", err)
	}
	original, err := readAll(originalReader)
	if err != nil {
		t.Fatal(err)
	}
	originalSize, _, err := image.DecodeConfig(bytes.NewReader(original))
	if err != nil || originalSize.Width != 8 || originalSize.Height != 8 || originalKey == changedKey {
		t.Fatalf("original dimensions/cache key = %+v, %v", originalSize, err)
	}
	if err := assets.Delete(db.Ctx, adminAccess(), uploaded.ID); err != nil {
		t.Fatal(err)
	}
	for _, cachedKey := range []string{changedKey, originalKey} {
		if ok, err := binaryStore.Exists(db.Ctx, cachedKey); err != nil || ok {
			t.Fatalf("deleted asset cache %q still exists: %v", cachedKey, err)
		}
	}
	if ok, err := binaryStore.Exists(db.Ctx, uploaded.StorageKey); err != nil || !ok {
		t.Fatal("original missing after cache cleanup", err)
	}
}

func TestDownloadVariantCustomSize(t *testing.T) {
	db := dbtest.New(t)
	binaryStore, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	assets := service.NewAssetService(store.NewAssets(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), binaryStore)
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 10, G: 20, B: 30, A: 255})
		}
	}
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	uploaded, err := assets.Upload(db.Ctx, adminAccess(), user.ID, nil, "photo.png", bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}

	// Custom download at an exact size in a chosen format.
	_, mimeType, reader, err := assets.DownloadVariant(db.Ctx, adminAccess(), uploaded.ID, 4, 6, "stretch", "png", 90)
	if err != nil {
		t.Fatalf("download variant: %v", err)
	}
	if mimeType != "image/png" {
		t.Fatalf("mime = %s, want image/png", mimeType)
	}
	content, err := readAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil || cfg.Width != 4 || cfg.Height != 6 {
		t.Fatalf("download dimensions = %+v, %v; want 4x6", cfg, err)
	}

	// Invalid parameters are rejected before any rendering.
	for _, tc := range []struct {
		width, height, quality int
		mode, format           string
	}{
		{0, 10, 82, "fit", "jpeg"},
		{10, 0, 82, "fit", "jpeg"},
		{9000, 10, 82, "fit", "jpeg"},
		{10, 10, 0, "fit", "jpeg"},
		{10, 10, 101, "fit", "jpeg"},
		{10, 10, 82, "bogus", "jpeg"},
		{10, 10, 82, "fit", "bmp"},
	} {
		if _, _, _, err := assets.DownloadVariant(db.Ctx, adminAccess(), uploaded.ID, tc.width, tc.height, tc.mode, tc.format, tc.quality); err == nil {
			t.Fatalf("accepted invalid download params: %+v", tc)
		}
	}
}

func TestSVGUploadStoresSanitizedImageAsset(t *testing.T) {
	db := dbtest.New(t)
	binaryStore, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "svg-admin", "svg-admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	assets := service.NewAssetService(store.NewAssets(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), binaryStore)
	input := `<svg xmlns="http://www.w3.org/2000/svg" width="32" height="24" onload="alert(1)"><script>alert(2)</script><rect width="32" height="24"/></svg>`
	uploaded, err := assets.Upload(db.Ctx, adminAccess(), user.ID, nil, "safe.svg", strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if uploaded.Type != core.AssetTypeImage || uploaded.MimeType != "image/svg+xml" ||
		uploaded.Width == nil || *uploaded.Width != 32 || uploaded.Height == nil || *uploaded.Height != 24 {
		t.Fatalf("unexpected sanitized SVG asset: %+v", uploaded)
	}
	reader, err := binaryStore.Open(db.Ctx, uploaded.StorageKey)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	stored, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(stored), "script") || strings.Contains(string(stored), "onload") {
		t.Fatalf("active SVG content survived sanitization: %s", stored)
	}
}

func readAll(r io.Reader) ([]byte, error) {
	closer, ok := r.(io.ReadCloser)
	if ok {
		defer func() { _ = closer.Close() }()
	}
	return io.ReadAll(r)
}

func TestWatermarkAssetCache(t *testing.T) {
	db := dbtest.New(t)
	binaryStore, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := store.NewAssets(db.Pool, db.Queries())
	assets := service.NewAssetService(repo, repo, binaryStore)
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	if err = png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	uploaded, err := assets.Upload(db.Ctx, adminAccess(), user.ID, nil, "source.png", bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	logo, err := assets.Upload(db.Ctx, adminAccess(), user.ID, nil, "logo.png", bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	config := core.ThumbnailConfig{Name: "wm-cache", Mode: "fit", Width: 8, Height: 8, Format: "png", Quality: 85, HighResolution: 1, Transformations: []core.ThumbnailTransform{{Type: "watermark", Size: 4, Position: "bottom-right", Opacity: 100, AssetID: logo.ID}}}
	svc := service.NewThumbnailConfigService(store.NewThumbnailConfigs(db.Queries()))
	svc.SetWatermarkAssets(assets)
	if _, err = svc.Create(db.Ctx, core.UserAccess{}, config); !errors.Is(err, core.ErrForbidden) {
		t.Fatal("missing settings permission accepted")
	}
	if _, err = svc.Create(db.Ctx, adminAccess(), config); err != nil {
		t.Fatal(err)
	}
	saved, err := svc.GetByName(db.Ctx, config.Name)
	if err != nil || saved == nil || len(saved.Transformations) != 1 || saved.Transformations[0].AssetID != logo.ID {
		t.Fatalf("round trip: %+v %v", saved, err)
	}
	fetch := func() string {
		t.Helper()
		key, _, r, err := assets.Thumbnail(db.Ctx, adminAccess(), uploaded.ID, *saved)
		if err != nil {
			t.Fatal(err)
		}
		_ = r.Close()
		return key
	}
	first := fetch()
	if first != fetch() {
		t.Fatal("cache miss")
	}
	buf.Reset()
	img.Set(0, 0, color.Black)
	if err = png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if _, err = assets.ReplaceFile(db.Ctx, adminAccess(), user.ID, logo.ID, "logo.png", io.NopCloser(bytes.NewReader(buf.Bytes()))); err != nil {
		t.Fatal(err)
	}
	if first == fetch() {
		t.Fatal("old watermark after asset replacement")
	}
}
