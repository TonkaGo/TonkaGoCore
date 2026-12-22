package service_test

// Recursive subtree deletion for assets: a folder delete removes the
// whole subtree including versions (cascade), nothing else.

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/storage"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestAssetDeleteRemovesWholeSubtree(t *testing.T) {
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
	sub, err := assets.CreateFolder(ctx, adminAccess(), user.ID, &folder.ID, "unter")
	if err != nil {
		t.Fatalf("create subfolder: %v", err)
	}
	var childID int64
	if err := db.Pool.QueryRow(db.Ctx,
		`INSERT INTO assets (parent_id, filename, path, type, created_by)
		 VALUES ($1, 'bild.png', '/ordner/unter/bild.png', 'image', $2) RETURNING id`,
		sub.ID, user.ID).Scan(&childID); err != nil {
		t.Fatalf("insert child asset: %v", err)
	}
	sibling, err := assets.CreateFolder(ctx, adminAccess(), user.ID, nil, "nebenan")
	if err != nil {
		t.Fatalf("create sibling folder: %v", err)
	}

	images, err := assets.AssetIDsByType(ctx, "image")
	if err != nil || len(images) != 1 || images[0] != childID {
		t.Fatalf("image candidates: %v, %v", images, err)
	}
	videos, err := assets.AssetIDsByType(ctx, "video")
	if err != nil || len(videos) != 0 {
		t.Fatalf("video candidates: %v, %v", videos, err)
	}
	locks := store.NewEditLocks(db.Queries())
	if _, err := locks.Acquire(ctx, "asset", childID, user.ID, 10); err != nil {
		t.Fatal(err)
	}
	if err := assets.Delete(ctx, core.UserAccess{IsAdmin: true, UserID: user.ID + 1}, folder.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("locked descendant delete: %v", err)
	}
	if ok, err := locks.Release(ctx, "asset", childID, user.ID); err != nil || !ok {
		t.Fatal(err)
	}
	if err := assets.Delete(ctx, adminAccess(), folder.ID); err != nil {
		t.Fatalf("delete subtree: %v", err)
	}
	for _, deleted := range []int64{sub.ID, childID} {
		found, err := assets.Get(ctx, adminAccess(), deleted)
		if err != nil || found != nil {
			t.Fatalf("asset %d after subtree delete = %v, %v", deleted, found, err)
		}
	}
	if found, err := assets.Get(ctx, adminAccess(), sibling.ID); err != nil || found == nil {
		t.Fatalf("sibling after subtree delete = %v, %v", found, err)
	}
}

// A locked asset is write-protected: it, and every folder holding it,
// refuses deletion until the lock is lifted; the subtree lock reaches
// every descendant.
func TestAssetDeleteRefusesLockedSubtreeAndSubtreeLockPropagates(t *testing.T) {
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
	sub, err := assets.CreateFolder(ctx, adminAccess(), user.ID, &folder.ID, "unter")
	if err != nil {
		t.Fatalf("create subfolder: %v", err)
	}

	count, err := assets.SetLockedSubtree(ctx, adminAccess(), folder.ID, true)
	if err != nil || count != 2 {
		t.Fatalf("lock subtree = %d, %v", count, err)
	}
	if locked, _ := assets.Get(ctx, adminAccess(), sub.ID); locked == nil || !locked.Locked {
		t.Fatalf("child not locked by the subtree lock: %+v", locked)
	}
	if _, err := assets.SetLocked(ctx, adminAccess(), folder.ID, false); err != nil {
		t.Fatalf("unlock folder only: %v", err)
	}
	if err := assets.Delete(ctx, adminAccess(), folder.ID); err == nil {
		t.Fatal("folder with a locked child deleted")
	}
	if _, err := assets.SetLockedSubtree(ctx, adminAccess(), folder.ID, false); err != nil {
		t.Fatalf("unlock subtree: %v", err)
	}
	if err := assets.Delete(ctx, adminAccess(), folder.ID); err != nil {
		t.Fatalf("delete after unlock: %v", err)
	}
}
