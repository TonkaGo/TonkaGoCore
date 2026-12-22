package store_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestTemplateInheritanceBeforeFilteringAndPagination(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	repo := store.NewObjects(db.Pool, db.Queries())
	class, err := store.NewObjectClasses(db.Queries()).Create(ctx, core.NewObjectClass{
		Key: "product", Name: "Product",
		Definition: json.RawMessage(`{"fields":[
			{"name":"title","type":"input","localized":true},
			{"name":"color","type":"input"},{"name":"rank","type":"input"}
		]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	create := func(key, path string, parentID *int64, inherit, published bool, data string) core.Object {
		t.Helper()
		object, err := repo.Create(ctx, core.Object{
			Key: key, Path: path, Type: core.ObjectTypeObject, ClassID: &class.ID,
			ParentID: parentID, InheritParent: inherit, Published: published, Data: json.RawMessage(data),
		}, core.ObjectVersionCommand{})
		if err != nil {
			t.Fatal(err)
		}
		return object
	}
	parent := create("parent", "/parent", nil, false, true, `{"title":{"de":"Mantel","en":"Coat"},"color":"red","rank":"b"}`)
	child := create("child", "/parent/child", &parent.ID, true, true, `{"title":{"de":""},"rank":"c"}`)
	grandchild := create("grandchild", "/parent/child/grandchild", &child.ID, true, true, `{"title":{"en":null},"color":null}`)
	create("independent", "/independent", nil, false, true, `{"color":"red","rank":"a"}`)
	hidden := create("hidden", "/hidden", nil, false, false, `{"title":{"en":"Secret"},"color":"red"}`)
	hiddenChild := create("hiddenchild", "/hidden/hiddenchild", &hidden.ID, true, true, `{}`)

	if _, err := repo.SaveVersion(ctx, core.ObjectVersionCommand{
		ObjectID: parent.ID, SystemActor: true, Kind: versioning.KindSave,
		Data:        json.RawMessage(`{"title":{"en":"Draft"},"color":"blue","rank":"z"}`),
		ContentHash: "draft", BaseVersion: 0,
	}); err != nil {
		t.Fatal(err)
	}
	for i, key := range []string{"independent", "parent", "child"} {
		page, err := repo.ListForTemplate(ctx, core.ObjectListFilter{
			ClassKey: "product", Fields: []core.ListCondition{{Field: "color", Value: "red"}},
			Order: "rank asc", Page: i + 1, PerPage: 1,
		})
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 3 || page.Pages != 3 || len(page.Items) != 1 || page.Items[0].Key != key {
			t.Fatalf("page %d = %#v, want %s", i+1, page, key)
		}
	}
	likePage, err := repo.ListForTemplate(ctx, core.ObjectListFilter{
		ClassKey: "product", Fields: []core.ListCondition{{Field: "color", Value: "eD", Like: true}},
		Order: "rank asc", Page: 2, PerPage: 2,
	})
	if err != nil || likePage.Total != 3 || len(likePage.Items) != 1 || likePage.Items[0].ID != child.ID {
		t.Fatalf("inherited LIKE filter = %#v, %v", likePage, err)
	}
	page, err := repo.ListForTemplate(ctx, core.ObjectListFilter{ClassKey: "product", ID: &grandchild.ID})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("grandchild listing = %#v, %v", page, err)
	}
	var data map[string]any
	if err := json.Unmarshal(page.Items[0].Data, &data); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"title": map[string]any{"de": "", "en": nil}, "color": nil, "rank": "c"}
	if !reflect.DeepEqual(data, want) {
		t.Fatalf("grandchild = %#v, want %#v", data, want)
	}
	page, err = repo.ListForTemplate(ctx, core.ObjectListFilter{ClassKey: "product", ID: &hiddenChild.ID})
	if err != nil || page.Total != 0 {
		t.Fatalf("unpublished ancestor visible: %#v, %v", page, err)
	}
	for _, path := range []string{"/parent/child/grandchild", "/hidden/hiddenchild"} {
		object, err := repo.ObjectForTemplate(ctx, nil, path)
		if err != nil {
			t.Fatal(err)
		}
		if path == "/hidden/hiddenchild" {
			if object != nil {
				t.Fatalf("unpublished ancestor visible by path: %#v", object)
			}
		} else if object == nil || !json.Valid(object.Data) {
			t.Fatalf("published object missing: %#v", object)
		} else {
			var single map[string]any
			if err := json.Unmarshal(object.Data, &single); err != nil || !reflect.DeepEqual(single, want) {
				t.Fatalf("single object = %#v, %v", single, err)
			}
		}
	}
	byID, err := repo.ObjectForTemplate(ctx, &grandchild.ID, "")
	if err != nil || byID == nil {
		t.Fatalf("published object by id = %#v, %v", byID, err)
	}
	var byIDData map[string]any
	if err := json.Unmarshal(byID.Data, &byIDData); err != nil || !reflect.DeepEqual(byIDData, want) {
		t.Fatalf("object by id = %#v, %v", byIDData, err)
	}
	if _, err := db.Pool.Exec(ctx, `UPDATE objects SET data = '{"color":"green"}' WHERE id = $1`, parent.ID); err != nil {
		t.Fatal(err)
	}
	page, err = repo.ListForTemplate(ctx, core.ObjectListFilter{
		ClassKey: "product", Fields: []core.ListCondition{{Field: "color", Value: "green"}},
	})
	if err != nil || page.Total != 2 {
		t.Fatalf("updated live parent values = %#v, %v", page, err)
	}
	if _, err := db.Pool.Exec(ctx, `UPDATE objects SET data = '{"title":3}' WHERE id = $1`, parent.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ListForTemplate(ctx, core.ObjectListFilter{ClassKey: "product"}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("invalid localized data must fail: %v", err)
	}
	if _, err := db.Pool.Exec(ctx, `UPDATE objects SET data = '{}', parent_id = $1, inherit_parent = true WHERE id = $2`, grandchild.ID, parent.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ListForTemplate(ctx, core.ObjectListFilter{ClassKey: "product"}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("inheritance cycle must fail: %v", err)
	}
	otherClass, err := store.NewObjectClasses(db.Queries()).Create(ctx, core.NewObjectClass{
		Key: "other", Name: "Other", Definition: json.RawMessage(`{"fields":[]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `UPDATE objects SET parent_id = NULL, class_id = $1, inherit_parent = false WHERE id = $2`, otherClass.ID, parent.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ListForTemplate(ctx, core.ObjectListFilter{ClassKey: "product"}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("parent of another class must fail: %v", err)
	}
}
