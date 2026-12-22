package bundlehost

import (
	"errors"
	"fmt"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestObjectStatesShowDraftsAndInheritedValues(t *testing.T) {
	db := dbtest.New(t)
	ctx, queries := db.Ctx, db.Queries()
	classStore := store.NewObjectClasses(queries)
	host := &Host{
		classes:     service.NewClassServiceWithMigration(classStore, store.NewObjects(db.Pool, queries)),
		objects:     service.NewObjectService(store.NewObjects(db.Pool, queries), store.NewVersions(queries), classStore),
		objectQuery: store.NewObjectQuery(queries),
	}
	host.objects.EnableInheritanceWrites()
	class, err := host.classes.Create(ctx, core.UserAccess{IsAdmin: true}, "Item", "Item", []byte(`{"allow_inheritance": true, "fields": [
		{"name": "title", "type": "input", "localized": true},
		{"name": "price", "type": "number"},
		{"name": "size", "type": "select", "options": ["S", "M"]},
		{"name": "erp", "type": "input", "locked": true},
		{"name": "secret", "type": "password"}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	var userID int64
	if err := db.Pool.QueryRow(ctx, `INSERT INTO users (username, email, password_hash, display_name) VALUES ('editor', 'e@example.com', 'x', 'E') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	all := core.PathRights{List: true, View: true, Create: true, Save: true, Publish: true}
	access := func(hidden string) bundle.Access {
		grants := []core.WorkspaceGrant{{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/", Rights: all}}
		if hidden != "" {
			grants = append(grants, core.WorkspaceGrant{RoleID: 1, ElementType: core.ElementObject, PathPrefix: hidden})
		}
		return bundleaccess.FromUser(core.UserAccess{UserID: userID, Workspaces: grants})
	}
	editor := access("")
	detail, err := host.ClassDetail(ctx, editor, class.ID)
	if err != nil || !detail.AllowInheritance || fmt.Sprint(detail.Fields[2].Options) != "[{S S} {M M}]" || !detail.Fields[3].Locked || detail.Fields[0].Locked {
		t.Fatalf("class = %+v, %v", detail, err)
	}
	write := func(row bundle.ObjectImport) int64 {
		t.Helper()
		row.ClassKey = "item"
		result, err := host.ImportObject(ctx, editor, row, false)
		if err != nil {
			t.Fatal(err)
		}
		return result.ID
	}
	// The dry run knows that a variant needs a published product.
	write(bundle.ObjectImport{Key: "draft", Data: map[string]any{"price": 1}})
	if _, err := host.ImportObject(ctx, editor, bundle.ObjectImport{ClassKey: "item", ParentPath: "/draft", Key: "s", Publish: true}, true); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("variant of a draft = %v", err)
	}
	product := write(bundle.ObjectImport{Key: "tent", Publish: true, Data: map[string]any{"title": map[string]any{"de": "Zelt"}, "price": 10, "secret": "hidden"}})
	variant := write(bundle.ObjectImport{ParentPath: "/tent", Key: "tent-s", Data: map[string]any{"size": "S"}})
	// A draft of the product reaches the variant before it is published.
	write(bundle.ObjectImport{ID: product, Data: map[string]any{"price": 12}})

	states, err := host.ChildStates(ctx, editor, product)
	if err != nil || len(states) != 1 {
		t.Fatalf("children = %+v, %v", states, err)
	}
	state := states[0]
	if state.ID != variant || !state.Inherits || state.Published || fmt.Sprint(state.Own) != "map[size:S]" ||
		fmt.Sprintf("%v %v %v", state.Data["title"], state.Data["price"], state.Data["size"]) != "map[de:Zelt] 12 S" {
		t.Fatalf("variant = %+v", state)
	}
	if _, leaked := state.Data["secret"]; leaked {
		t.Fatal("the password field is visible")
	}
	parent, err := host.ObjectState(ctx, editor, product)
	if err != nil || parent == nil || parent.Inherits || fmt.Sprint(parent.Data["price"]) != "12" {
		t.Fatalf("product = %+v, %v", parent, err)
	}

	// Published values: the draft price stays out, a variant without
	// visible or published parents too.
	write(bundle.ObjectImport{ID: variant, Publish: true, Data: map[string]any{"size": "M"}})
	published := true
	live := func(access bundle.Access, inherited bool) string {
		t.Helper()
		text := ""
		query := bundle.ObjectQuery{ClassID: class.ID, Published: &published, Inherited: inherited}
		if err := host.EachObject(ctx, access, query, func(object bundle.Object) bool {
			if _, leaked := object.Data["secret"]; leaked {
				t.Fatal("the password field is visible")
			}
			text += fmt.Sprintf("%s %v %v %v;", object.Key, object.Data["title"], object.Data["price"], object.Data["size"])
			return true
		}); err != nil {
			t.Fatal(err)
		}
		return text
	}
	if got := live(editor, false); got != "tent map[de:Zelt] 10 <nil>;tent-s <nil> <nil> M;" {
		t.Errorf("own values = %s", got)
	}
	if got := live(editor, true); got != "tent map[de:Zelt] 10 <nil>;tent-s map[de:Zelt] 10 M;" {
		t.Errorf("inherited values = %s", got)
	}
	grants := []core.WorkspaceGrant{
		{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/", Rights: all}, {RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/tent"},
		{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/tent/tent-s", Rights: all},
	}
	if got := live(bundleaccess.FromUser(core.UserAccess{UserID: userID, Workspaces: grants}), true); got != "" {
		t.Errorf("variant of a hidden product = %s", got)
	}
	if err := host.EachObject(ctx, editor, bundle.ObjectQuery{Inherited: true}, nil); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("inherited values of drafts = %v", err)
	}

	if state, err := host.ObjectState(ctx, access("/tent"), variant); err != nil || state != nil {
		t.Fatalf("hidden object = %+v, %v", state, err)
	}
	if states, err := host.ChildStates(ctx, access("/tent/tent-s"), product); err != nil || len(states) != 0 {
		t.Fatalf("hidden child = %+v, %v", states, err)
	}
	if _, err := host.ChildStates(ctx, access("/tent"), product); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("children of a hidden object = %v", err)
	}
	if _, err := host.ObjectState(ctx, bundle.Access{}, product); !errors.Is(err, bundle.ErrNoAccess) {
		t.Fatalf("no access = %v", err)
	}
}
