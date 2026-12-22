package service_test

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestInheritedStudioGridUsesWorkingValuesAndAncestorRights(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "GridProduct", `{"allow_inheritance":true,"fields":[
		{"name":"title","type":"input"},
		{"name":"caption","type":"input","localized":true}
	]}`)
	parent := mustCreateObject(t, f, "grid-parent", "GridProduct", `{"title":"Old","caption":{"de":"Alt","en":"Old"}}`)
	if _, err := f.objects.Publish(ctx, adminAccess(), f.userID, parent.ID, 1); err != nil {
		t.Fatal(err)
	}
	f.objects.EnableInheritanceWrites()
	first, err := f.objects.CreateInheritedObject(ctx, adminAccess(), f.userID, parent.ID, "first", map[string]any{"title": "Alpha"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.objects.CreateInheritedObject(ctx, adminAccess(), f.userID, parent.ID, "second", map[string]any{"caption": map[string]any{"de": ""}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.objects.Save(ctx, adminAccess(), f.userID, parent.ID,
		jsonMap(t, `{"title":"Middle","caption":{"de":"Neu","en":"Needle"}}`), 2, nil); err != nil {
		t.Fatal(err)
	}
	search, err := f.objects.GridForStudio(ctx, adminAccess(), core.ObjectGridFilter{ClassKey: "gridproduct", Query: "Needle"})
	if err != nil || search.Total != 3 {
		t.Fatalf("search inherited working values = %+v, %v", search, err)
	}
	page, err := f.objects.GridForStudio(ctx, adminAccess(), core.ObjectGridFilter{ClassKey: "gridproduct", Order: "title asc", Page: 1, PerPage: 1})
	if err != nil || page.Total != 3 || len(page.Items) != 1 || page.Items[0].ID != first.ID {
		t.Fatalf("first sorted page = %+v, %v", page, err)
	}
	page, err = f.objects.GridForStudio(ctx, adminAccess(), core.ObjectGridFilter{ClassKey: "gridproduct", Order: "title asc", Page: 3, PerPage: 1})
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != second.ID {
		t.Fatalf("third sorted page = %+v, %v", page, err)
	}
	var data map[string]any
	if err := json.Unmarshal(page.Items[0].Data, &data); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(data, map[string]any{"title": "Middle", "caption": map[string]any{"de": "", "en": "Needle"}}) {
		t.Fatalf("effective grid data = %#v", data)
	}
	childOnly := core.UserAccess{Workspaces: []core.WorkspaceGrant{
		{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/", Rights: core.PathRights{List: true}},
		{RoleID: 1, ElementType: core.ElementObject, PathPrefix: first.Path, Rights: core.PathRights{View: true}},
	}}
	page, err = f.objects.GridForStudio(ctx, childOnly, core.ObjectGridFilter{ClassKey: "gridproduct", Query: "Needle"})
	if err != nil || page.Total != 0 || len(page.Items) != 0 {
		t.Fatalf("grid leaked inaccessible ancestor values = %+v, %v", page, err)
	}
	for _, user := range []core.UserAccess{adminAccess(), childOnly} {
		for _, query := range []string{"", "Needle"} {
			unpublished := false
			filter := core.ObjectGridFilter{ClassKey: "gridproduct", ParentID: parent.ID, Published: &unpublished, Query: query, Page: 2, PerPage: 1}
			got, err := f.objects.GridForStudio(ctx, user, filter)
			if err != nil {
				t.Fatal(err)
			}
			if user.IsAdmin {
				if got.Total != 2 || len(got.Items) != 1 || got.Items[0].ID != second.ID {
					t.Fatalf("inherited page %q: %+v", query, got)
				}
				filter.Page = 3
				got, err = f.objects.GridForStudio(ctx, user, filter)
				if err != nil || got.Total != 2 || got.Pages != 2 || len(got.Items) != 0 {
					t.Fatalf("past end %q: %+v, %v", query, got, err)
				}
			} else if got.Total != 0 || len(got.Items) != 0 {
				t.Fatalf("restricted count %q: %+v", query, got)
			}
		}
	}
	childOnly.Workspaces = append(childOnly.Workspaces, core.WorkspaceGrant{
		RoleID: 2, ElementType: core.ElementObject, PathPrefix: parent.Path, Rights: core.PathRights{View: true},
	})
	page, err = f.objects.GridForStudio(ctx, childOnly, core.ObjectGridFilter{ClassKey: "gridproduct", Query: "Needle"})
	if err != nil || page.Total != 3 {
		t.Fatalf("grid did not union ancestor rights across roles = %+v, %v", page, err)
	}
	page, err = f.objects.GridForStudio(ctx, childOnly, core.ObjectGridFilter{ClassKey: "gridproduct", Page: 2, PerPage: 1, Order: "id asc"})
	if err != nil || page.Total != 3 || len(page.Items) != 1 || page.Items[0].ID != first.ID {
		t.Fatalf("union rights page: %+v, %v", page, err)
	}
	published := true
	page, err = f.objects.GridForStudio(ctx, adminAccess(), core.ObjectGridFilter{ClassKey: "gridproduct", Published: &published})
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != parent.ID {
		t.Fatalf("published grid filter = %+v, %v", page, err)
	}
	grandchild, err := f.objects.CreateInheritedObject(ctx, adminAccess(), f.userID, second.ID, "third",
		map[string]any{"caption": nil}, 0)
	if err != nil {
		t.Fatal(err)
	}
	page, err = f.objects.GridForStudio(ctx, adminAccess(), core.ObjectGridFilter{ClassKey: "gridproduct", Query: "third"})
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != grandchild.ID {
		t.Fatalf("multilevel inherited grid = %+v, %v", page, err)
	}
	if err := json.Unmarshal(page.Items[0].Data, &data); err != nil {
		t.Fatal(err)
	}
	if data["title"] != "Middle" || data["caption"] != nil {
		t.Fatalf("explicit null in inherited grid = %#v", data)
	}
	if _, err := f.db.Pool.Exec(ctx, "UPDATE objects SET parent_id = $1, inherit_parent = true WHERE id = $2", second.ID, parent.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.objects.GridForStudio(ctx, adminAccess(), core.ObjectGridFilter{ClassKey: "gridproduct"}); err == nil {
		t.Fatal("cyclic inheritance unexpectedly appeared in grid")
	}
}

func mustCreateChildObject(t *testing.T, f fixtures, parentID int64, key, className, data string) core.Object {
	t.Helper()
	object, err := f.objects.CreateObject(t.Context(), adminAccess(), f.userID, &parentID, key, className, jsonMap(t, data), 0)
	if err != nil {
		t.Fatalf("create object %s: %v", key, err)
	}
	return object
}

func TestGridForStudioListsSubtreeBelowParent(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "GridProduct", `{"fields":[{"name":"title","type":"input"}]}`)
	folder, err := f.objects.CreateFolder(ctx, adminAccess(), f.userID, nil, "orders", 0)
	if err != nil {
		t.Fatal(err)
	}
	inside := mustCreateChildObject(t, f, folder.ID, "inside", "GridProduct", `{"title":"Inside"}`)
	deep := mustCreateChildObject(t, f, inside.ID, "deep", "GridProduct", `{"title":"Deep"}`)
	mustCreateObject(t, f, "elsewhere", "GridProduct", `{"title":"Elsewhere"}`)

	page, err := f.objects.GridForStudio(ctx, adminAccess(), core.ObjectGridFilter{ParentID: folder.ID})
	if err != nil || page.Total != 2 {
		t.Fatalf("subtree grid = %+v, %v", page, err)
	}
	ids := map[int64]bool{inside.ID: true, deep.ID: true}
	for _, item := range page.Items {
		if !ids[item.ID] {
			t.Fatalf("unexpected grid row outside the subtree: %+v", item)
		}
	}
	page, err = f.objects.GridForStudio(ctx, adminAccess(), core.ObjectGridFilter{ParentID: inside.ID})
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != deep.ID {
		t.Fatalf("nested subtree grid = %+v, %v", page, err)
	}
	// Compare early pagination with a text search matching the same visible
	// subtree, even when an inaccessible object sorts between the two rows.
	editor := core.UserAccess{Workspaces: []core.WorkspaceGrant{
		{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/", Rights: core.PathRights{List: true}},
		{RoleID: 1, ElementType: core.ElementObject, PathPrefix: folder.Path, Rights: core.PathRights{View: true}},
	}}
	for _, order := range []string{"key asc", "key desc", "class desc", "published asc", "path desc", "updated_at asc", "created_at desc", "id asc"} {
		for n := 1; n <= 3; n++ {
			filter := core.ObjectGridFilter{ClassKey: "gridproduct", Order: order, Page: n, PerPage: 1}
			got, err := f.objects.GridForStudio(ctx, editor, filter)
			if err != nil {
				t.Fatal(err)
			}
			filter.Query = "orders"
			want, err := f.objects.GridForStudio(ctx, editor, filter)
			if err != nil || got.Total != 2 || !reflect.DeepEqual(got, want) {
				t.Fatalf("%s page %d: %+v vs %+v, %v", order, n, got, want, err)
			}
		}
	}
	if _, err := f.objects.GridForStudio(ctx, adminAccess(), core.ObjectGridFilter{ParentID: 999999}); err == nil {
		t.Fatal("missing parent unexpectedly accepted")
	}
}

func TestStudioGridLargePage(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	class := mustClass(t, f, "GridLarge", `{"fields":[{"name":"title","type":"input"}]}`)
	_, err := f.db.Pool.Exec(ctx, `INSERT INTO objects (key,path,type,class_id,data)
 SELECT 'row-'||n, '/row-'||n,'object',$1,jsonb_build_object('title',repeat('x',256))
 FROM generate_series(1,10000) n`, class.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, user := range []core.UserAccess{adminAccess(), {Workspaces: []core.WorkspaceGrant{{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/", Rights: core.PathRights{List: true, View: true}}}}} {
		start := time.Now()
		for i := 0; i < 5; i++ {
			page, err := f.objects.GridForStudio(ctx, user, core.ObjectGridFilter{ClassKey: class.Key, Order: "id desc", Page: 2, PerPage: 25})
			if err != nil || page.Total != 10000 || page.Pages != 400 || len(page.Items) != 25 || page.Items[0].Key != "row-9975" || page.Items[24].Key != "row-9951" {
				t.Fatalf("invalid page: %d items, total %d, %v", len(page.Items), page.Total, err)
			}
		}
		t.Logf("admin=%v, mean page time %v", user.IsAdmin, time.Since(start)/5)
		start = time.Now()
		for i := 0; i < 3; i++ {
			page, err := f.objects.GridForStudio(ctx, user, core.ObjectGridFilter{ClassKey: class.Key, Query: "row-99", Order: "title asc", Page: 2, PerPage: 25})
			if err != nil || page.Total != 111 || len(page.Items) != 25 {
				t.Fatal(page.Total, len(page.Items), err)
			}
		}
		t.Logf("admin=%v, mean search time %v", user.IsAdmin, time.Since(start)/3)
	}
}

func TestStudioGridWorkspaceBoundaries(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	class := mustClass(t, f, "GridRules", `{"fields":[{"name":"title","type":"input"},{"name":"secret","type":"password"}]}`)
	_, err := f.db.Pool.Exec(ctx, `INSERT INTO objects(key,path,type,class_id,data,published)
 SELECT k,p,'object',$1,jsonb_build_object('title',k,'secret','unsearchable'),true
 FROM (VALUES ('a','/catalog/a'),('b','/catalog/private/b'),('c','/catalog/private/shared/c'),('d','/catalogue/d'),('e','/catalog/%_/e'),('f','/catalog/other/f')) AS entries(k,p)`, class.ID)
	if err != nil {
		t.Fatal(err)
	}
	viewer := core.UserAccess{Workspaces: []core.WorkspaceGrant{
		{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/", Rights: core.PathRights{List: true}},
		{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "catalog/", Rights: core.RightsAll},
		{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/catalog/private", Rights: core.RightsNone},
		{RoleID: 2, ElementType: core.ElementObject, PathPrefix: "/catalog/private/shared", Rights: core.RightsAll},
		{RoleID: 1, ElementType: core.ElementObject, PathPrefix: "/catalog/%_", Rights: core.RightsNone},
	}}
	published := true
	for _, q := range []string{"", "catalog"} {
		for i, key := range []string{"f", "c", "a", ""} {
			page, err := f.objects.GridForStudio(ctx, viewer, core.ObjectGridFilter{ClassKey: class.Key, Query: q, Order: "title desc", Published: &published, Page: i + 1, PerPage: 1})
			if err != nil || page.Total != 3 || page.Pages != 3 {
				t.Fatalf("query %q page %d: %v %+v", q, i, err, page)
			}
			if key == "" {
				if len(page.Items) != 0 {
					t.Fatal("unexpected extra page")
				}
				continue
			}
			if len(page.Items) != 1 || page.Items[0].Key != key {
				t.Fatal(page)
			}
		}
	}
	page, err := f.objects.GridForStudio(ctx, viewer, core.ObjectGridFilter{ClassKey: class.Key, Query: "unsearchable"})
	if err != nil || page.Total != 0 {
		t.Fatal(err, page.Total)
	}
}
