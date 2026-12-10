package service_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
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
	childOnly.Workspaces = append(childOnly.Workspaces, core.WorkspaceGrant{
		RoleID: 2, ElementType: core.ElementObject, PathPrefix: parent.Path, Rights: core.PathRights{View: true},
	})
	page, err = f.objects.GridForStudio(ctx, childOnly, core.ObjectGridFilter{ClassKey: "gridproduct", Query: "Needle"})
	if err != nil || page.Total != 3 {
		t.Fatalf("grid did not union ancestor rights across roles = %+v, %v", page, err)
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
	if _, err := f.objects.GridForStudio(ctx, adminAccess(), core.ObjectGridFilter{ParentID: 999999}); err == nil {
		t.Fatal("missing parent unexpectedly accepted")
	}
}
