package service_test

// External image edits (bundle.ImageAssetHost): an AI edit reads the
// upright image and stores the result as a new, re-encoded version.

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/storage"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func encodedImage(t *testing.T, w, h int, asJPEG bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	var err error
	if asJPEG {
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90})
	} else {
		err = png.Encode(&buf, img)
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestReplaceImageStoresReencodedVersion(t *testing.T) {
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
	ctx := t.Context()
	uploaded, err := assets.Upload(ctx, adminAccess(), user.ID, nil, "foto.jpg", bytes.NewReader(encodedImage(t, 64, 48, true)))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}

	// Read for the edit: PNG, scaled to the long side.
	data, w, h, err := assets.ImageForEdit(ctx, adminAccess(), uploaded.ID, 32)
	if err != nil || w != 32 || h != 24 {
		t.Fatalf("image for edit: %v %dx%d", err, w, h)
	}
	if !bytes.HasPrefix(data, []byte("\x89PNG")) {
		t.Fatal("image for edit must be PNG")
	}

	// A PNG result is stored in the asset's format (JPEG) as a new version.
	updated, err := assets.ReplaceImage(ctx, adminAccess(), user.ID, uploaded.ID, encodedImage(t, 80, 60, false))
	if err != nil {
		t.Fatalf("replace: %v", err)
	}
	if updated.Width == nil || *updated.Width != 80 || updated.MimeType != "image/jpeg" {
		t.Fatalf("updated asset %+v", updated)
	}
	history, err := assets.History(ctx, adminAccess(), uploaded.ID)
	if err != nil || len(history) < 2 {
		t.Fatalf("history: %v (%d entries)", err, len(history))
	}

	// Garbage, empty data and users without the save right are refused.
	if _, err := assets.ReplaceImage(ctx, adminAccess(), user.ID, uploaded.ID, []byte("<svg onload=alert(1)>")); err == nil {
		t.Fatal("non-image accepted")
	}
	if _, err := assets.ReplaceImage(ctx, adminAccess(), user.ID, uploaded.ID, nil); err == nil {
		t.Fatal("empty image accepted")
	}
	if _, err := assets.ReplaceImage(ctx, core.UserAccess{UserID: 999}, 999, uploaded.ID, encodedImage(t, 8, 8, false)); err == nil {
		t.Fatal("user without rights replaced the image")
	}
}
