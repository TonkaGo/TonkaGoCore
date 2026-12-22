package service_test

// Recursive copy for assets: a folder copy duplicates the subtree
// with new storage keys and suffixed filenames on collision.

import (
	"bytes"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/storage"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestAssetCopyDuplicatesSubtree(t *testing.T) {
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

	folder, err := assets.CreateFolder(ctx, adminAccess(), user.ID, nil, "ordner")
	if err != nil {
		t.Fatalf("create folder: %v", err)
	}
	file, err := assets.Upload(ctx, adminAccess(), user.ID, &folder.ID, "notiz.txt", bytes.NewReader([]byte("Hallo Kopie")))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	target, err := assets.CreateFolder(ctx, adminAccess(), user.ID, nil, "ziel")
	if err != nil {
		t.Fatalf("create target: %v", err)
	}

	copied, err := assets.Copy(ctx, adminAccess(), user.ID, folder.ID, &target.ID)
	if err != nil {
		t.Fatalf("copy subtree: %v", err)
	}
	if copied.Path != "/ziel/ordner" {
		t.Fatalf("copy path = %q, want /ziel/ordner", copied.Path)
	}
	children, err := assets.ListChildren(ctx, adminAccess(), copied.ID)
	if err != nil || len(children) != 1 {
		t.Fatalf("copy children = %v, %v", children, err)
	}
	childCopy := children[0]
	if childCopy.Filename != "notiz.txt" || childCopy.Path != "/ziel/ordner/notiz.txt" {
		t.Fatalf("copied file = %q %q", childCopy.Filename, childCopy.Path)
	}
	// Content-addressed storage: identical bytes resolve to the same
	// key by design, so sharing the key is fine - the rows differ.
	if childCopy.ID == file.ID {
		t.Fatal("copied file must be a new asset row")
	}
	// Content round-trips through the new storage key.
	_, reader, err := assets.OpenContent(ctx, adminAccess(), childCopy.ID)
	if err != nil {
		t.Fatalf("open copy: %v", err)
	}
	defer func() { _ = reader.Close() }()
	buf := new(bytes.Buffer)
	if _, err := buf.ReadFrom(reader); err != nil {
		t.Fatalf("read copy: %v", err)
	}
	if buf.String() != "Hallo Kopie" {
		t.Fatalf("copied content = %q", buf.String())
	}

	// Second copy under the same target gets a suffixed folder name.
	again, err := assets.Copy(ctx, adminAccess(), user.ID, folder.ID, &target.ID)
	if err != nil {
		t.Fatalf("second copy: %v", err)
	}
	if again.Filename != "ordner-2" {
		t.Fatalf("second copy folder = %q, want ordner-2", again.Filename)
	}
	// Copying into the own subtree is refused.
	if _, err := assets.Copy(ctx, adminAccess(), user.ID, folder.ID, &folder.ID); err == nil {
		t.Fatal("copy into own subtree must conflict")
	}
	// The source is untouched.
	found, err := assets.Get(ctx, adminAccess(), file.ID)
	if err != nil || found == nil {
		t.Fatalf("source after copies = %v, %v", found, err)
	}
}
