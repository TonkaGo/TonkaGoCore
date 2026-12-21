package service_test

// DB tests for the recycle bin (delete → snapshot → restore at the
// original path) across the three element kinds.

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/storage"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

// jsonUnmarshal is a tiny helper for the restorer closures.
func jsonUnmarshal(payload string, target any) error {
	return json.Unmarshal([]byte(payload), target)
}

// objectKeyOf extracts the key from an object payload (test helper).
func objectKeyOf(payload string) string {
	var object core.Object
	_ = json.Unmarshal([]byte(payload), &object)
	return object.Key
}

// mustLocalBinary creates the asset binary store for the fixture.
func mustLocalBinary(t *testing.T) *storage.Local {
	t.Helper()
	local, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	return local
}

type binFixture struct {
	db         *dbtest.DB
	recycleBin *service.RecycleBinService
	admin      core.UserAccess
	userID     int64
	documents  *service.DocumentService
	assets     *service.AssetService
	pageID     int64
	pagePath   string
}

func newBinFixture(t *testing.T) *binFixture {
	db := dbtest.New(t)
	queries := db.Queries()
	documentsStore := store.NewDocuments(db.Pool, queries)
	assetStore := store.NewAssets(db.Pool, queries)
	recycleStore := store.NewRecycleBin(queries)

	// Restorers match the app.go wiring (state services recreate).
	admin := adminAccess()
	auth := service.NewAuthService(store.NewUsers(queries), store.NewAccess(queries))
	user, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	documents := service.NewDocumentService(documentsStore, store.NewVersions(queries))
	assets := service.NewAssetService(assetStore, assetStore, mustLocalBinary(t))
	objects := service.NewObjectService(store.NewObjects(db.Pool, queries), store.NewVersions(queries), store.NewObjectClasses(queries))

	documents.SetRecycleBin(func(ctx context.Context, entry core.NewRecycleBinEntry) { _, _ = recycleStore.Insert(ctx, entry) })
	assets.SetRecycleBin(func(ctx context.Context, entry core.NewRecycleBinEntry) { _, _ = recycleStore.Insert(ctx, entry) })
	objects.SetRecycleBin(func(ctx context.Context, entry core.NewRecycleBinEntry) { _, _ = recycleStore.Insert(ctx, entry) })

	restorers := map[string]service.ElementRestorer{
		core.ElementKindDocument: func(ctx context.Context, kind, elementType, payload string, userID int64) (string, error) {
			var document core.Document
			if err := jsonUnmarshal(payload, &document); err != nil {
				return "", err
			}
			var parentID *int64
			if document.ParentID != nil {
				if _, err := documentsStore.Get(ctx, *document.ParentID); err == nil {
					parentID = document.ParentID
				}
			}
			created, err := documents.Create(ctx, admin, user.ID, core.NewDocument{
				SiteID: document.SiteID, ParentID: parentID, Key: document.Key,
				Type: document.Type, Template: document.Template, Language: document.Language,
			})
			if err != nil {
				return "", err
			}
			return created.Path, nil
		},
		core.ElementKindAsset: func(ctx context.Context, kind, elementType, payload string, userID int64) (string, error) {
			var asset core.Asset
			if err := jsonUnmarshal(payload, &asset); err != nil {
				return "", err
			}
			if asset.Type == core.AssetTypeFolder {
				created, err := assets.CreateFolder(ctx, admin, 0, nil, asset.Filename)
				if err != nil {
					return "", err
				}
				return created.Path, nil
			}
			created, err := assets.RestoreFile(ctx, admin, nil, asset)
			if err != nil {
				return "", err
			}
			return created.Path, nil
		},
		core.ElementKindObject: func(ctx context.Context, kind, elementType, payload string, userID int64) (string, error) {
			created, err := objects.CreateFolder(ctx, admin, 0, nil, objectKeyOf(payload), 0)
			if err != nil {
				return "", err
			}
			return created.Path, nil
		},
	}

	// Document tree: /ordner/seite (documents carry created_by FKs, so
	// a real user is needed; the loaded access carries the UserID for
	// deleted_by).
	folder, err := documents.Create(db.Ctx, admin, user.ID, core.NewDocument{SiteID: 1, Key: "ordner", Type: "folder"})
	if err != nil {
		t.Fatalf("create folder: %v", err)
	}
	page, err := documents.Create(db.Ctx, admin, user.ID, core.NewDocument{SiteID: 1, ParentID: &folder.ID, Key: "seite", Type: "document", Language: "de"})
	if err != nil {
		t.Fatalf("create page: %v", err)
	}

	return &binFixture{
		db: db, recycleBin: service.NewRecycleBinService(recycleStore, restorers),
		admin: admin, userID: user.ID, documents: documents, assets: assets,
		pageID: page.ID, pagePath: "/ordner/seite",
	}
}

func TestRecycleBinRestoreDocument(t *testing.T) {
	f := newBinFixture(t)

	// Delete the page: it lands in the bin.
	if err := f.documents.Delete(f.db.Ctx, core.UserAccess{IsAdmin: true, UserID: f.userID}, f.pageID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	entries, err := f.recycleBin.List(f.db.Ctx, f.admin)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries = %+v, %v", entries, err)
	}
	if entries[0].Path != f.pagePath || entries[0].ElementType != "document" || entries[0].DeletedBy == "" {
		t.Fatalf("entry = %+v", entries[0])
	}

	// Restore: back at the original path. The element is recreated (new
	// ID), so the check resolves it by path.
	restored, err := f.recycleBin.Restore(f.db.Ctx, f.admin, entries[0].ID)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if restored.Path != f.pagePath {
		t.Fatalf("restored path = %q", restored.Path)
	}
	// Bin is empty after restore.
	entries, _ = f.recycleBin.List(f.db.Ctx, f.admin)
	if len(entries) != 0 {
		t.Fatalf("bin after restore = %+v", entries)
	}
}

func TestRecycleBinRestoreOccupiedPathRefused(t *testing.T) {
	f := newBinFixture(t)

	if err := f.documents.Delete(f.db.Ctx, core.UserAccess{IsAdmin: true, UserID: f.userID}, f.pageID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	entries, _ := f.recycleBin.List(f.db.Ctx, f.admin)
	parent, err := f.documents.GetByPath(f.db.Ctx, f.admin, "/ordner")
	if err != nil || parent == nil {
		t.Fatal("missing fixture parent", err)
	}
	replacement, err := f.documents.Create(f.db.Ctx, f.admin, f.userID, core.NewDocument{SiteID: 1, ParentID: &parent.ID, Key: "seite", Type: "document", Language: "de"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.recycleBin.Restore(f.db.Ctx, f.admin, entries[0].ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("restore: %v", err)
	}
	current, err := f.documents.GetByPath(f.db.Ctx, f.admin, f.pagePath)
	if err != nil || current == nil || current.ID != replacement.ID {
		t.Fatal("replacement changed", err)
	}
	remaining, err := f.recycleBin.List(f.db.Ctx, f.admin)
	if err != nil || len(remaining) != 1 {
		t.Fatal("lost snapshot", err)
	}
}

func TestRecycleBinAdminOnly(t *testing.T) {
	f := newBinFixture(t)
	user := core.UserAccess{UserID: f.userID}
	if _, err := f.recycleBin.List(f.db.Ctx, user); !errors.Is(err, core.ErrForbidden) {
		t.Fatal(err)
	}
	if _, err := f.recycleBin.Restore(f.db.Ctx, user, 1); !errors.Is(err, core.ErrForbidden) {
		t.Fatal(err)
	}
	if err := f.recycleBin.Purge(f.db.Ctx, user, 1); !errors.Is(err, core.ErrForbidden) {
		t.Fatal(err)
	}
}

func TestRecycleBinPurge(t *testing.T) {
	f := newBinFixture(t)

	if err := f.documents.Delete(f.db.Ctx, core.UserAccess{IsAdmin: true, UserID: f.userID}, f.pageID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	entries, _ := f.recycleBin.List(f.db.Ctx, f.admin)
	if err := f.recycleBin.Purge(f.db.Ctx, f.admin, entries[0].ID); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if err := f.recycleBin.Purge(f.db.Ctx, f.admin, entries[0].ID); err == nil {
		t.Fatal("second purge must be not found")
	}
	entries, _ = f.recycleBin.List(f.db.Ctx, f.admin)
	if len(entries) != 0 {
		t.Fatalf("bin after purge = %+v", entries)
	}
}
