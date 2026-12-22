package bundlehost

import (
	"encoding/json"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// A select list that is filled from objects tells a bundle only about the
// objects that its user may view.
func TestClassDetailOptionsFollowRights(t *testing.T) {
	db := dbtest.New(t)
	queries := db.Queries()
	ctx := t.Context()
	admin := core.UserAccess{IsAdmin: true}
	classes := service.NewClassServiceWithMigration(store.NewObjectClasses(queries), store.NewObjects(db.Pool, queries))
	objects := service.NewObjectService(store.NewObjects(db.Pool, queries), store.NewVersions(queries), store.NewObjectClasses(queries))
	options := service.NewSelectOptionService(store.NewSelectOptions(queries))
	options.SetObjectLister(objects)
	options.SetClassLister(store.NewObjectClasses(queries))
	host := &Host{objects: objects, classes: classes, options: options}
	for name, definition := range map[string]string{
		"Supplier": `{"fields":[{"name":"title","type":"input"}]}`,
		"Product":  `{"fields":[{"name":"supplier","type":"select","options_provider":"suppliers"},{"name":"size","type":"select","options":["S","M"]}]}`,
	} {
		if _, err := classes.Create(ctx, admin, name, name, []byte(definition)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Pool.Exec(ctx, `INSERT INTO objects (key, path, type, class_id, published, data)
		SELECT k, '/' || k, 'object', (SELECT id FROM object_classes WHERE name = 'Supplier'), true, jsonb_build_object('title', k) FROM unnest(ARRAY['open', 'secret']) AS k`); err != nil {
		t.Fatal(err)
	}
	if _, err := options.Create(ctx, admin, "suppliers", "Suppliers", "", false, json.RawMessage(`[]`), "supplier", "title", json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	var product int64
	if err := db.Pool.QueryRow(ctx, `SELECT id FROM object_classes WHERE name = 'Product'`).Scan(&product); err != nil {
		t.Fatal(err)
	}
	grants := []core.WorkspaceGrant{{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/open", Rights: core.RightsAll}}
	for name, c := range map[string]struct {
		access bundle.Access
		want   int
	}{
		"system":           {bundleaccess.System("test"), 2},
		"one supplier":     {bundleaccess.FromUser(core.UserAccess{UserID: 7, Workspaces: grants}), 1},
		"no source class":  {bundleaccess.FromUser(core.UserAccess{UserID: 7, Workspaces: grants, AllowedClasses: []string{"product"}}), 0},
		"no object at all": {bundleaccess.FromUser(core.UserAccess{UserID: 7}), 0},
	} {
		detail, err := host.ClassDetail(ctx, c.access, product)
		if err != nil {
			t.Fatal(err)
		}
		if got := detail.Fields[0].Options; len(got) != c.want || c.want == 1 && got[0].Label != "open" {
			t.Errorf("%s: suppliers = %v, want %d", name, got, c.want)
		}
		if len(detail.Fields[1].Options) != 2 {
			t.Errorf("%s: fixed options = %v", name, detail.Fields[1].Options)
		}
	}
}
