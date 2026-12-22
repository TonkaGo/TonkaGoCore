package service_test

// Regression test: uploads that could carry executable code are
// refused by the extension blocklist before anything is stored.

import (
	"bytes"
	"image"
	"image/jpeg"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/storage"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestUploadRejectsExecutableExtensions(t *testing.T) {
	db := dbtest.New(t)
	binaryStore, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "ext-admin", "ext-admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	assets := service.NewAssetService(store.NewAssets(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), binaryStore)
	for _, name := range []string{"payload.php", "run.sh", "app.exe", "code.js", "page.html", "script.vbs", "tool.jar"} {
		_, err := assets.Upload(db.Ctx, adminAccess(), user.ID, nil, name, strings.NewReader("content"))
		if err == nil {
			t.Fatalf("upload of %s was accepted", name)
		}
		if !strings.Contains(err.Error(), "ausführbarem Inhalt") {
			t.Fatalf("unexpected error for %s: %v", name, err)
		}
	}

	// Double extensions must not smuggle a blocked type past the
	// final-suffix check.
	for _, name := range []string{"photo.php.txt", "notes.txt.php", "archive.tar.gz.exe"} {
		_, err := assets.Upload(db.Ctx, adminAccess(), user.ID, nil, name, strings.NewReader("content"))
		if err == nil {
			t.Fatalf("upload of %s was accepted", name)
		}
		if !strings.Contains(err.Error(), "ausführbarem Inhalt") {
			t.Fatalf("unexpected error for %s: %v", name, err)
		}
	}

	// Content-based refusal: code/markup hiding behind a harmless
	// name is rejected by magic bytes and markers.
	for _, tc := range []struct {
		name    string
		content string
	}{
		{"evil.txt", "MZ\x90\x00binary payload"},
		{"evil.txt", "\x7fELFbinary payload"},
		{"evil.txt", "#!/bin/sh\necho pwned\n"},
		{"evil.txt", "<?php echo 'x'; ?>"},
		{"evil.txt", "<html><script>alert(1)</script></html>"},
		{"evil.txt", "PK\x03\x04zip payload"},
		{"evil.dat", "<%@ page import=\"java.io.*\" %>"},
	} {
		_, err := assets.Upload(db.Ctx, adminAccess(), user.ID, nil, tc.name, strings.NewReader(tc.content))
		if err == nil {
			t.Fatalf("upload of %q with code content was accepted", tc.name)
		}
		// HTML content is refused by the earlier mime check with its
		// own message; every other code shape uses the shared text.
		if !strings.Contains(err.Error(), "ausführbarem Inhalt") && !strings.Contains(err.Error(), "HTML-Dateien") {
			t.Fatalf("unexpected error for content %q: %v", tc.content, err)
		}
	}

	// Harmless text still uploads (no false positives on prose).
	if _, err := assets.Upload(db.Ctx, adminAccess(), user.ID, nil, "notizen.txt", strings.NewReader("Hallo Welt, dies ist ein Text.")); err != nil {
		t.Fatalf("harmless text upload refused: %v", err)
	}
}

// Folder uploads recreate the tree per file; an already existing
// folder must surface as a clean conflict, never as a raw
// unique-constraint error from the database.
func TestCreateFolderDuplicateIsConflictNotRawDbError(t *testing.T) {
	db := dbtest.New(t)
	binaryStore, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "folder-admin", "folder-admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	assets := service.NewAssetService(store.NewAssets(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), binaryStore)
	if _, err := assets.CreateFolder(db.Ctx, adminAccess(), user.ID, nil, "Demo Gallery"); err != nil {
		t.Fatalf("create folder: %v", err)
	}
	_, err = assets.CreateFolder(db.Ctx, adminAccess(), user.ID, nil, "Demo Gallery")
	if err == nil {
		t.Fatal("duplicate folder was accepted")
	}
	if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "assets_path_key") {
		t.Fatalf("raw database error leaked: %v", err)
	}
	if !strings.Contains(err.Error(), "existiert bereits") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// Drag & drop sorting: the stored sibling order (sort_index) drives
// gallery sequences; folders stay grouped above files by default.
func TestAssetReorderSortsChildren(t *testing.T) {
	db := dbtest.New(t)
	binaryStore, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "reorder-admin", "reorder-admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	assetStore := store.NewAssets(db.Pool, db.Queries())
	assets := service.NewAssetService(assetStore, assetStore, binaryStore)
	ctx := db.Ctx

	parent, err := assets.CreateFolder(ctx, adminAccess(), user.ID, nil, "Galerie")
	if err != nil {
		t.Fatal(err)
	}
	sub, err := assets.CreateFolder(ctx, adminAccess(), user.ID, &parent.ID, "zz-unterordner")
	if err != nil {
		t.Fatal(err)
	}
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, name := range []string{"a.jpg", "b.jpg", "c.jpg"} {
		asset, err := assets.Upload(ctx, adminAccess(), user.ID, &parent.ID, name, bytes.NewReader(photo.Bytes()))
		if err != nil {
			t.Fatalf("upload %s: %v", name, err)
		}
		ids = append(ids, asset.ID)
	}

	order := func() []string {
		children, err := assetStore.ListChildren(ctx, parent.ID)
		if err != nil {
			t.Fatal(err)
		}
		names := make([]string, 0, len(children))
		for _, child := range children {
			names = append(names, child.Filename)
		}
		return names
	}
	// Default: folder first, then files by name.
	if got := order(); len(got) != 4 || got[0] != "zz-unterordner" || got[1] != "a.jpg" || got[3] != "c.jpg" {
		t.Fatalf("default order = %v", got)
	}

	// Drag c.jpg to the front of the files (free sorting).
	if err := assets.Reorder(ctx, adminAccess(), &parent.ID, []int64{sub.ID, ids[2], ids[0], ids[1]}); err != nil {
		t.Fatalf("reorder: %v", err)
	}
	if got := order(); len(got) != 4 || got[0] != "zz-unterordner" || got[1] != "c.jpg" || got[2] != "a.jpg" || got[3] != "b.jpg" {
		t.Fatalf("reordered = %v, want folder, c, a, b", got)
	}

	// An id from another parent is refused.
	if err := assets.Reorder(ctx, adminAccess(), &parent.ID, []int64{parent.ID}); err == nil {
		t.Fatal("foreign id accepted")
	}
	// Locked children refuse reordering.
	if _, err := assetStore.SetLocked(ctx, ids[0], true); err != nil {
		t.Fatal(err)
	}
	if err := assets.Reorder(ctx, adminAccess(), &parent.ID, []int64{ids[0]}); err == nil {
		t.Fatal("locked reorder accepted")
	}
	// Rights are enforced.
	if err := assets.Reorder(ctx, noAccess(), &parent.ID, []int64{ids[0]}); err == nil {
		t.Fatal("reorder without rights accepted")
	}
}
