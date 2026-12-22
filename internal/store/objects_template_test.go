package store_test

// DB-backed tests for the template object listings (ListForTemplate
// and ObjectForTemplate, internal/store/objects_template.go).

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

func TestObjectInheritanceFlagPersistence(t *testing.T) {
	db := dbtest.New(t)
	defer db.Pool.Close()
	repo := store.NewObjects(db.Pool, db.Queries())
	class, err := store.NewObjectClasses(db.Queries()).Create(db.Ctx, core.NewObjectClass{
		Key: "product", Name: "Product", Definition: json.RawMessage(`{"fields":[]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := repo.Create(db.Ctx, core.Object{
		Key: "product", Path: "/product", Type: core.ObjectTypeObject,
		ClassID: &class.ID, Data: json.RawMessage(`{}`),
	}, core.ObjectVersionCommand{})
	if err != nil {
		t.Fatal(err)
	}
	if parent.InheritParent {
		t.Fatal("ordinary objects must not inherit by default")
	}
	child, err := repo.Create(db.Ctx, core.Object{
		Key: "large", Path: "/product/large", Type: core.ObjectTypeObject,
		ParentID: &parent.ID, ClassID: &class.ID, InheritParent: true,
		Data: json.RawMessage(`{}`),
	}, core.ObjectVersionCommand{})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := repo.Get(db.Ctx, child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded == nil || !loaded.InheritParent {
		t.Fatalf("inheritance flag not persisted: %+v", loaded)
	}
	_, err = repo.Create(db.Ctx, core.Object{
		Key: "invalid", Path: "/invalid", Type: core.ObjectTypeObject,
		ClassID: &class.ID, InheritParent: true, Data: json.RawMessage(`{}`),
	}, core.ObjectVersionCommand{})
	if err == nil {
		t.Fatal("inheritance without a parent must be rejected")
	}
}

func TestListForTemplate(t *testing.T) {
	db := dbtest.New(t)
	defer db.Pool.Close()
	repo := store.NewObjects(db.Pool, sqlc.New(db.Pool))
	ctx := context.Background()

	class, err := store.NewObjectClasses(sqlc.New(db.Pool)).Create(ctx, core.NewObjectClass{
		Key:        "teaseritem",
		Name:       "TeaserItem",
		Definition: json.RawMessage(`{"fields":[{"name":"title","type":"input"},{"name":"category","type":"select","options":["a","b"]}]}`),
	})
	if err != nil {
		t.Fatal(err)
	}

	// One folder plus five objects, two of them in category b.
	folder, err := repo.Create(ctx, core.Object{
		Key:  "teaser-folder",
		Path: "/teaser-folder",
		Type: core.ObjectTypeFolder,
		Data: json.RawMessage("{}"),
	}, core.ObjectVersionCommand{Version: 1})
	if err != nil {
		t.Fatal(err)
	}
	type itemRow struct {
		key      string
		title    string
		category string
	}
	items := []itemRow{}
	for i := 1; i <= 5; i++ {
		category := "a"
		if i > 3 {
			category = "b"
		}
		items = append(items, itemRow{
			key:      "item-" + string(rune('0'+i)),
			title:    "Hans " + string(rune('A'+i)),
			category: category,
		})
	}
	for _, item := range items {
		classID := class.ID
		folderID := folder.ID
		if _, err := repo.Create(ctx, core.Object{
			Key:       item.key,
			Path:      "/teaser-folder/" + item.key,
			Type:      core.ObjectTypeObject,
			ClassID:   &classID,
			ParentID:  &folderID,
			Published: true,
			Data:      mustJSON(map[string]any{"title": item.title, "category": item.category}),
		}, core.ObjectVersionCommand{Version: 1}); err != nil {
			t.Fatal(err)
		}
	}
	// Unpublished sixth object must never appear.
	classID := class.ID
	folderID := folder.ID
	if _, err := repo.Create(ctx, core.Object{
		Key:      "item-9",
		Path:     "/teaser-folder/item-9",
		Type:     core.ObjectTypeObject,
		ClassID:  &classID,
		ParentID: &folderID,
		Data:     mustJSON(map[string]any{"title": "Hans Versteckt", "category": "a"}),
	}, core.ObjectVersionCommand{Version: 1}); err != nil {
		t.Fatal(err)
	}

	t.Run("lists published only with pagination", func(t *testing.T) {
		page, err := repo.ListForTemplate(ctx, core.ObjectListFilter{ClassKey: "teaseritem", Page: 1, PerPage: 3})
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Items) != 3 || page.Total != 5 || page.Pages != 2 {
			t.Fatalf("page = %+v", page)
		}
	})

	t.Run("equality filter on jsonb field", func(t *testing.T) {
		page, err := repo.ListForTemplate(ctx, core.ObjectListFilter{
			ClassKey: "teaseritem",
			Fields:   []core.ListCondition{{Field: "category", Value: "b"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 2 {
			t.Fatalf("total = %d, want 2", page.Total)
		}
	})

	t.Run("like filter on jsonb field", func(t *testing.T) {
		page, err := repo.ListForTemplate(ctx, core.ObjectListFilter{
			ClassKey: "teaseritem",
			Fields:   []core.ListCondition{{Field: "title", Like: true, Value: "hans"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 5 {
			t.Fatalf("total = %d, want 5", page.Total)
		}
	})

	t.Run("order by jsonb field desc", func(t *testing.T) {
		page, err := repo.ListForTemplate(ctx, core.ObjectListFilter{
			ClassKey: "teaseritem",
			Order:    "title desc",
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Items) == 0 || page.Items[0].Key != "item-5" {
			t.Fatalf("first item = %+v", page.Items[0])
		}
	})

	t.Run("unknown class yields empty page", func(t *testing.T) {
		page, err := repo.ListForTemplate(ctx, core.ObjectListFilter{ClassKey: "missing"})
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 0 || len(page.Items) != 0 {
			t.Fatalf("page = %+v", page)
		}
	})

	t.Run("single object by path and id", func(t *testing.T) {
		byPath, err := repo.ObjectForTemplate(ctx, nil, "/teaser-folder/item-1")
		if err != nil || byPath == nil {
			t.Fatalf("by path: %v", err)
		}
		byID, err := repo.ObjectForTemplate(ctx, &byPath.ID, "")
		if err != nil || byID == nil || byID.Key != "item-1" {
			t.Fatalf("by id: %v", err)
		}
		missing, err := repo.ObjectForTemplate(ctx, nil, "/nope")
		if err != nil || missing != nil {
			t.Fatalf("missing = %+v, %v", missing, err)
		}
	})
}

func mustJSON(value map[string]any) json.RawMessage {
	encoded, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return encoded
}
