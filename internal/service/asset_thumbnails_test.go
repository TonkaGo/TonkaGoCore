package service_test

// Regression test for the thumbnail cache (Phase 3): the generated
// thumbnail must be stored under its logical cache key and be served on
// the second request (ARCHITECTURE.md §8).

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/storage"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func TestThumbnailCacheIsReadable(t *testing.T) {
	db := dbtest.New(t)
	binaryStore, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	assets := service.NewAssetService(store.NewAssets(db.Queries()), store.NewAssets(db.Queries()), binaryStore)

	// Assets carry a created_by FK, so a real user is needed.
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "s3cret-password", "Admin", true)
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

	config := core.ThumbnailConfig{
		ID:      1,
		Name:    "thumb",
		Width:   4,
		Height:  4,
		Mode:    "focus",
		Format:  "jpeg",
		Quality: 82,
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

	config.Width = 2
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
}

func readAll(r io.Reader) ([]byte, error) {
	closer, ok := r.(io.ReadCloser)
	if ok {
		defer func() { _ = closer.Close() }()
	}
	return io.ReadAll(r)
}
