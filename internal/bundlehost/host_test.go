package bundlehost

// Bundle host adapter tests: rights-scoped object access through the
// public bundle.Host (db-backed; skipped without TEST_DATABASE_URL).

import (
	"crypto/rand"
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

const bundleTestClass = `{
	"name": "DemoItem",
	"fields": [
		{ "name": "title", "type": "input", "required": true, "localized": true }
	]
}`

func bundleHostFixtures(t *testing.T) (*Host, bundle.Access, bundle.Access) {
	t.Helper()
	db := dbtest.New(t)
	queries := db.Queries()
	classes := service.NewClassServiceWithMigration(store.NewObjectClasses(queries), store.NewObjects(db.Pool, queries))
	objects := service.NewObjectService(store.NewObjects(db.Pool, queries), store.NewVersions(queries), store.NewObjectClasses(queries))
	if _, err := classes.Create(db.Ctx, core.UserAccess{IsAdmin: true}, "DemoItem", "DemoItem", []byte(bundleTestClass)); err != nil {
		t.Fatalf("create class: %v", err)
	}
	host := &Host{objects: objects, classes: classes}
	system := bundleaccess.System("test")
	user := bundleaccess.FromUser(core.UserAccess{UserID: 42})
	return host, system, user
}

func TestBundleHostSystemObjectLifecycle(t *testing.T) {
	host, system, _ := bundleHostFixtures(t)
	ctx := t.Context()

	folderID, err := host.EnsureFolder(ctx, system, "/Bundles/Demo")
	if err != nil {
		t.Fatalf("ensure folder: %v", err)
	}
	if folderID < 1 {
		t.Fatalf("folder id %d", folderID)
	}
	parent := folderID
	created, err := host.CreateObject(ctx, system, bundle.NewObject{
		ParentID: &parent, Key: "erstes", ClassKey: "DemoItem",
		Data: map[string]any{"title": map[string]any{"de": "Hallo"}}, Published: true,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	object, err := host.GetObject(ctx, system, created.ID)
	if err != nil || object == nil {
		t.Fatalf("get: %v", err)
	}
	if object.ClassKey != "demoitem" || !object.Published {
		t.Fatalf("object %+v", object)
	}

	if err := host.UpdateObject(ctx, system, created.ID, map[string]any{"title": map[string]any{"de": "Neu"}}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := host.UnpublishObject(ctx, system, created.ID); err != nil {
		t.Fatalf("unpublish: %v", err)
	}
	object, _ = host.GetObject(ctx, system, created.ID)
	if object.Published {
		t.Fatal("object still published")
	}
	if err := host.PublishObject(ctx, system, created.ID); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if err := host.DeleteObject(ctx, system, created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	object, err = host.GetObject(ctx, system, created.ID)
	if err != nil || object != nil {
		t.Fatalf("get after delete: %v %+v", err, object)
	}
}

func TestBundleHostListObjectsFiltersByClassAndRights(t *testing.T) {
	host, system, _ := bundleHostFixtures(t)
	ctx := t.Context()

	if _, err := host.CreateObject(ctx, system, bundle.NewObject{Key: "a", ClassKey: "DemoItem", Data: map[string]any{"title": map[string]any{"de": "A"}}}); err != nil {
		t.Fatalf("create a: %v", err)
	}
	if _, err := host.CreateObject(ctx, system, bundle.NewObject{Key: "b", ClassKey: "DemoItem", Data: map[string]any{"title": map[string]any{"de": "B"}}}); err != nil {
		t.Fatalf("create b: %v", err)
	}

	page, err := host.ListObjects(ctx, system, bundle.ObjectFilter{ClassKey: "demoitem"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("page %+v", page)
	}

	// Without rights the listing is denied (default deny).
	_, err = host.ListObjects(ctx, bundleaccess.FromUser(core.UserAccess{UserID: 7}), bundle.ObjectFilter{})
	if !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("denied list = %v, want ErrForbidden", err)
	}
}

func TestBundleHostCanMapsPathRights(t *testing.T) {
	host, _, _ := bundleHostFixtures(t)
	ctx := t.Context()

	admin := bundleaccess.FromUser(core.UserAccess{IsAdmin: true})
	allowed, err := host.Can(ctx, admin, bundle.KindObject, "/x", bundle.RightDelete)
	if err != nil || !allowed {
		t.Fatalf("admin can = %v %v", allowed, err)
	}
	scoped := bundleaccess.FromUser(core.UserAccess{UserID: 7})
	allowed, err = host.Can(ctx, scoped, bundle.KindObject, "/x", bundle.RightView)
	if err != nil || allowed {
		t.Fatalf("scoped can = %v %v, want false", allowed, err)
	}
	if _, err := host.Can(ctx, admin, bundle.KindObject, "/x", "unknown"); err == nil {
		t.Fatal("unknown right accepted")
	}
	if _, err := host.Can(ctx, admin, "planet", "/x", bundle.RightView); err == nil {
		t.Fatal("unknown kind accepted")
	}
}

func TestBundleHostUserAccessEnforcesRights(t *testing.T) {
	host, system, user := bundleHostFixtures(t)
	ctx := t.Context()

	// A non-admin access without workspace grants may not create.
	if _, err := host.CreateObject(ctx, user, bundle.NewObject{Key: "x", ClassKey: "DemoItem", Data: map[string]any{"title": map[string]any{"de": "X"}}}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("denied create = %v, want ErrForbidden", err)
	}
	// The system identity works.
	if _, err := host.CreateObject(ctx, system, bundle.NewObject{Key: "sys", ClassKey: "DemoItem", Data: map[string]any{"title": map[string]any{"de": "S"}}}); err != nil {
		t.Fatalf("system create: %v", err)
	}
}

func TestPublishedDocument(t *testing.T) {
	db := dbtest.New(t)
	h := &Host{documents: service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))}
	ctx := db.Ctx
	user, err := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries())).CreateUser(ctx, "fixture", "fixture@example.com", rand.Text()+"Z7!a", "Fixture", true)
	if err != nil {
		t.Fatal(err)
	}
	a := bundleaccess.FromUser(core.UserAccess{UserID: user.ID, IsAdmin: true})
	doc, err := h.CreateDocument(ctx, a, bundle.NewDocument{Key: "live", Type: "document"})
	if err != nil {
		t.Fatal(err)
	}
	value := func(text string) []bundle.Editable {
		return []bundle.Editable{{Name: "title", Type: "input", Data: map[string]any{"text": text}}}
	}
	if err = h.PublishDocument(ctx, a, doc.ID, value("public")); err != nil {
		t.Fatal(err)
	}
	if err = h.SaveDocumentEditables(ctx, a, doc.ID, value("draft")); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{0, doc.ID} {
		path := ""
		if id == 0 {
			path = doc.Path
		}
		d, v, e := h.PublishedDocument(ctx, a, id, path)
		if e != nil || d == nil || len(v) != 1 || v[0].Data["text"] != "public" {
			t.Fatalf("published: %v %v %v", d, v, e)
		}
	}
	if d, v, e := h.PublishedDocument(ctx, bundleaccess.FromUser(core.UserAccess{UserID: 7}), doc.ID, ""); e == nil || d != nil || v != nil {
		t.Fatal("unauthorized read")
	}
	if err = h.UnpublishDocument(ctx, a, doc.ID); err != nil {
		t.Fatal(err)
	}
	if d, v, e := h.PublishedDocument(ctx, a, doc.ID, ""); e != nil || d != nil || v != nil {
		t.Fatal("unpublished")
	}
}
