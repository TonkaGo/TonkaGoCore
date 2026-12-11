package service_test

// Recursive subtree deletion for assets: a folder delete removes the
// whole subtree including versions (cascade), nothing else.

import (
	"testing"

	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/storage"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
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
