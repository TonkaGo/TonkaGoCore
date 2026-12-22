package service_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/storage"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// endless is a video that never ends.
type endless struct{}

func (endless) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func TestImportVideo(t *testing.T) {
	db := dbtest.New(t)
	binaryStore, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	assets := service.NewAssetService(store.NewAssets(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), binaryStore)
	user, err := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries())).
		CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	mp4 := append([]byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom"), bytes.Repeat([]byte{1}, 5000)...)
	video := func(content io.Reader, source string) service.VideoImport {
		return service.VideoImport{Folder: "/external-videos", Filename: "coffee.exe", Content: content, Language: "de",
			Title: "Kaffee", Copyright: "Ada, Pexels", SourceURL: source}
	}
	asset, err := assets.ImportVideo(ctx, adminAccess(), user.ID, video(bytes.NewReader(mp4), "https://videos.example/1"))
	if err != nil {
		t.Fatal(err)
	}
	if asset.Path != "/external-videos/coffee.mp4" || asset.Type != core.AssetTypeVideo || asset.MimeType != "video/mp4" || asset.SizeBytes != int64(len(mp4)) {
		t.Fatalf("asset %+v", asset)
	}
	var metadata struct {
		Title     map[string]string `json:"title"`
		Copyright string            `json:"copyright"`
		SourceURL string            `json:"source_url"`
	}
	if err := json.Unmarshal(asset.Metadata, &metadata); err != nil || metadata.Title["de"] != "Kaffee" ||
		metadata.Copyright != "Ada, Pexels" || metadata.SourceURL != "https://videos.example/1" {
		t.Fatalf("metadata %s, %v", asset.Metadata, err)
	}
	again, err := assets.ImportVideo(ctx, adminAccess(), user.ID, video(bytes.NewReader(mp4), "https://videos.example/1"))
	if err != nil || again.ID != asset.ID {
		t.Fatalf("same source: %v, %d", err, again.ID)
	}
	other, err := assets.ImportVideo(ctx, adminAccess(), user.ID, video(bytes.NewReader(mp4), "https://videos.example/2"))
	if err != nil || other.Path != "/external-videos/coffee-2.mp4" {
		t.Fatalf("other source: %v, %s", err, other.Path)
	}

	for name, content := range map[string]io.Reader{
		"html": strings.NewReader("<html>login</html>"), "empty": strings.NewReader(""), "nil": nil,
		"too large": io.MultiReader(bytes.NewReader(mp4), endless{}),
	} {
		if _, err := assets.ImportVideo(ctx, adminAccess(), user.ID, video(content, "https://videos.example/3")); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := assets.ImportVideo(ctx, core.UserAccess{UserID: 999}, 999, video(bytes.NewReader(mp4), "")); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("user without rights: %v", err)
	}
}
