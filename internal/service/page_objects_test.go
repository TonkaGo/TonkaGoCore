package service_test

import (
	"encoding/json"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
	"github.com/TonkaGo/TonkaGoCore/site"
)

func TestPageObjectReader(t *testing.T) {
	db := dbtest.New(t)
	classes := store.NewObjectClasses(db.Queries())
	objects := store.NewObjects(db.Pool, db.Queries())
	class, err := classes.Create(db.Ctx, core.NewObjectClass{
		Key: "article", Name: "Article", Definition: json.RawMessage(`{"fields":[]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	create := func(key string, published bool, category string) core.Object {
		t.Helper()
		data, err := json.Marshal(map[string]string{"category": category, "title": key})
		if err != nil {
			t.Fatal(err)
		}
		object, err := objects.Create(db.Ctx, core.Object{
			Key: key, Path: "/" + key, Type: core.ObjectTypeObject, ClassID: &class.ID, Published: published, Data: data,
		}, core.ObjectVersionCommand{Version: 1})
		if err != nil {
			t.Fatal(err)
		}
		return object
	}
	public := create("public", true, "news")
	create("other", true, "events")
	hidden := create("hidden", false, "news")
	reader := service.NewPageObjectReader(service.NewObjectService(objects, store.NewVersions(db.Queries()), classes), "")
	page, err := reader.List(db.Ctx, site.ObjectFilter{ClassKey: "article", Fields: []site.ObjectCondition{{Field: "category", Value: "news"}}})
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != public.ID || page.Items[0].Data["title"] != "public" {
		t.Fatalf("published list = %#v, %v", page, err)
	}
	for _, get := range []func() (*site.Object, error){
		func() (*site.Object, error) { return reader.ByID(db.Ctx, hidden.ID) },
		func() (*site.Object, error) { return reader.ByPath(db.Ctx, "/hidden") },
	} {
		object, err := get()
		if err != nil || object != nil {
			t.Fatalf("unpublished object = %#v, %v", object, err)
		}
	}
	object, err := reader.ByPath(db.Ctx, "/public")
	if err != nil || object == nil || object.ID != public.ID || object.Data["category"] != "news" {
		t.Fatalf("published object = %#v, %v", object, err)
	}
	for _, filter := range []site.ObjectFilter{
		{},
		{ClassKey: "article", Fields: []site.ObjectCondition{{Field: "invalid field"}}},
		{ClassKey: "article", Order: "id desc; drop table objects"},
	} {
		if _, err := reader.List(db.Ctx, filter); err == nil {
			t.Fatalf("invalid filter accepted: %#v", filter)
		}
	}
}
