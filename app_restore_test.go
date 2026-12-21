package tonkago

import (
	"encoding/json"
	"errors"
	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/storage"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
	"testing"
)

func TestRecycleRestoreOriginalLocation(t *testing.T) {
	db := dbtest.New(t)
	q := db.Queries()
	a := store.NewAssets(db.Pool, q)
	disk, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	state := &service.AppState{Documents: service.NewDocumentService(store.NewDocuments(db.Pool, q), store.NewVersions(q)), Assets: service.NewAssetService(a, a, disk), Objects: service.NewObjectService(store.NewObjects(db.Pool, q), store.NewVersions(q), store.NewObjectClasses(q))}
	ctx := db.Ctx
	u, err := service.NewAuthService(store.NewUsers(q), store.NewAccess(q)).CreateUser(ctx, "admin", "admin@example.org", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	access := core.UserAccess{IsAdmin: true, UserID: u.ID}
	old := int64(99999)
	doc := core.Document{SiteID: 1, ParentID: &old, Key: "child", Path: "/parent/child", Type: "folder"}
	payload := func(v any) string {
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	asset := core.Asset{ParentID: &old, Filename: "child", Path: doc.Path, Type: "folder"}
	obj := core.Object{ParentID: &old, Key: "child", Path: doc.Path, Type: "folder"}
	cases := []func() (string, error){
		func() (string, error) { return restoreDocument(ctx, state, payload(doc), u.ID) },
		func() (string, error) { return restoreAsset(ctx, state, payload(asset), u.ID) },
		func() (string, error) { return restoreObject(ctx, state, payload(obj), u.ID) },
	}
	for i, restore := range cases {
		if _, err := restore(); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("missing parent %d: %v", i, err)
		}
	}
	if _, err := state.Documents.Create(ctx, access, u.ID, core.NewDocument{Key: "parent", Type: "folder", SiteID: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := state.Assets.CreateFolder(ctx, access, u.ID, nil, "parent"); err != nil {
		t.Fatal(err)
	}
	if _, err := state.Objects.CreateFolder(ctx, access, u.ID, nil, "parent", 0); err != nil {
		t.Fatal(err)
	}
	wrong := struct {
		core.Document
		BoundaryID int64
	}{doc, 99999}
	if _, err := restoreDocument(ctx, state, payload(wrong), u.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("changed site: %v", err)
	}
	for i, restore := range cases {
		if path, err := restore(); err != nil || path != doc.Path {
			t.Fatalf("restore %d: %s %v", i, path, err)
		}
	}
}
