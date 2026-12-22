package service

import (
	"context"
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// TestStaticRoutesMatchBuildAndValidate covers a route without any
// document (controller + view): validation, duplicate names, matching
// with placeholders, building by name and the cache invalidation.
func TestStaticRoutesMatchBuildAndValidate(t *testing.T) {
	db := dbtest.New(t)
	svc := NewStaticRoutesService(store.NewStaticRoutes(db.Pool))
	svc.SetDocumentLookup(func(context.Context, int64) (string, error) { return "/x", nil })
	ctx := db.Ctx

	shop, err := svc.Create(ctx, store.StaticRouteInput{
		Name: "shop_product", Pattern: "/shop/{category}/{id:[0-9]+}", Controller: "shop", View: "site/shop/product.html",
	})
	if err != nil {
		t.Fatal(err)
	}
	if shop.DocumentID != nil || shop.Priority != 1 {
		t.Fatalf("stored route: %+v", shop)
	}
	for name, input := range map[string]store.StaticRouteInput{
		"duplicate":   {Name: "shop_product", Pattern: "/other", Controller: "shop"},
		"no target":   {Name: "empty", Pattern: "/empty"},
		"bad pattern": {Name: "bad", Pattern: "shop/{id}", Controller: "shop"},
		"bad view":    {Name: "view", Pattern: "/v", View: "../secret.txt"},
		"bad name":    {Name: "Bad Name", Pattern: "/n", Controller: "shop"},
	} {
		if _, err := svc.Create(ctx, input); err == nil {
			t.Errorf("%s accepted", name)
		} else if name == "duplicate" && !errors.Is(err, core.ErrConflict) {
			t.Errorf("duplicate = %v, want conflict", err)
		}
	}

	route, values, err := svc.Match(ctx, nil, "/shop/shoes/42")
	if err != nil || route == nil || route.Name != "shop_product" || values["category"] != "shoes" || values["id"] != "42" {
		t.Fatalf("match: %+v %v %v", route, values, err)
	}
	if route, _, _ := svc.Match(ctx, nil, "/shop/shoes/abc"); route != nil {
		t.Error("regex placeholder ignored")
	}
	built, err := svc.Build(ctx, nil, "shop_product", map[string]string{"category": "shoes", "id": "42"})
	if err != nil || built != "/shop/shoes/42" {
		t.Fatalf("build: %q %v", built, err)
	}
	if _, err := svc.Build(ctx, nil, "missing", nil); err == nil {
		t.Error("unknown route built")
	}

	// A write is visible at once (cache invalidated).
	if _, err := svc.Update(ctx, shop.ID, store.StaticRouteInput{Name: "shop_product", Pattern: "/laden/{id}", Controller: "shop"}); err != nil {
		t.Fatal(err)
	}
	if route, _, _ := svc.Match(ctx, nil, "/shop/shoes/42"); route != nil {
		t.Error("old pattern still matches")
	}
	if route, values, _ := svc.Match(ctx, nil, "/laden/7"); route == nil || values["id"] != "7" {
		t.Error("new pattern not matched")
	}
	if err := svc.Delete(ctx, shop.ID); err != nil {
		t.Fatal(err)
	}
	if route, _, _ := svc.Match(ctx, nil, "/laden/7"); route != nil {
		t.Error("deleted route still matches")
	}
}
