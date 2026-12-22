package service_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/storage"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// An image a bundle fetched outside becomes an asset with alt text,
// copyright and source in a folder that is created on demand.
func TestImportImageCreatesAssetWithCopyright(t *testing.T) {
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
	image := service.ImageImport{
		Folder: "/external-images/coffee", Filename: "cafe.png", Data: encodedImage(t, 64, 48, true),
		Language: "de", Alt: "Café", Copyright: "Ada, CC BY 4.0", SourceURL: "https://images.example/1",
	}
	asset, err := assets.ImportImage(ctx, adminAccess(), user.ID, image)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	// The extension follows the real format.
	if asset.Path != "/external-images/coffee/cafe.jpg" || asset.MimeType != "image/jpeg" || asset.Width == nil || *asset.Width != 64 {
		t.Fatalf("asset %+v", asset)
	}
	var metadata struct {
		Alt       map[string]string `json:"alt"`
		Copyright string            `json:"copyright"`
		SourceURL string            `json:"source_url"`
	}
	if err := json.Unmarshal(asset.Metadata, &metadata); err != nil {
		t.Fatal(err)
	}
	if metadata.Alt["de"] != "Café" || metadata.Copyright != "Ada, CC BY 4.0" || metadata.SourceURL != image.SourceURL {
		t.Fatalf("metadata %+v", metadata)
	}

	// The same source is not stored twice, another one gets a free name.
	again, err := assets.ImportImage(ctx, adminAccess(), user.ID, image)
	if err != nil || again.ID != asset.ID {
		t.Fatalf("same source: %v, asset %d, want %d", err, again.ID, asset.ID)
	}
	image.SourceURL = "https://images.example/2"
	other, err := assets.ImportImage(ctx, adminAccess(), user.ID, image)
	if err != nil || other.Path != "/external-images/coffee/cafe-2.jpg" {
		t.Fatalf("other source: %v, %s", err, other.Path)
	}

	// Large images are scaled down.
	image.Filename, image.Data = "large", encodedImage(t, 5000, 10, false)
	large, err := assets.ImportImage(ctx, adminAccess(), user.ID, image)
	if err != nil || large.Width == nil || *large.Width != 4096 {
		t.Fatalf("large image: %v, %+v", err, large)
	}

	image.Data = []byte("<svg onload=alert(1)>")
	if _, err := assets.ImportImage(ctx, adminAccess(), user.ID, image); err == nil {
		t.Fatal("non-image accepted")
	}
	image.Data = bytes.Clone(encodedImage(t, 8, 8, false))
	if _, err := assets.ImportImage(ctx, core.UserAccess{UserID: 999}, 999, image); err == nil {
		t.Fatal("user without rights imported an image")
	}
}
