package site

import (
	"context"
	"testing"
)

func TestRegistryControllerKeySelection(t *testing.T) {
	var gotPageKey string
	capture := func(marker string) DocumentController {
		return func(_ context.Context, request DocumentRequest) (map[string]any, error) {
			gotPageKey = request.ControllerKey
			return map[string]any{"marker": marker}, nil
		}
	}
	registry, err := NewRegistry([]Registration{
		{Template: siteScopeTemplate, Controller: capture("global")},
		{SiteKey: "shop", Template: siteScopeTemplate, Key: "shop-v2", Controller: capture("shop-v2"), View: "site/documents/shop-v2.html", Params: map[string]any{"variant": "shop"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	// Template mode (no document key): the global template controller.
	data, err := registry.ExecuteFor(ctx, "shop", siteScopeTemplate, DocumentRequest{})
	if err != nil || data["marker"] != "global" || gotPageKey != siteScopeTemplate {
		t.Fatalf("template mode = %v, %v (key %q); want global", data, err, gotPageKey)
	}

	// Document key mode: strict registration under the key.
	data, err = registry.ExecuteResolved(ctx, "shop", siteScopeTemplate, "shop-v2", DocumentRequest{})
	if err != nil || data["marker"] != "shop-v2" || gotPageKey != "shop-v2" {
		t.Fatalf("key mode = %v, %v (key %q); want shop-v2", data, err, gotPageKey)
	}
	res := registry.ResolveFor("shop", siteScopeTemplate, "shop-v2")
	if res.View != "site/documents/shop-v2.html" || res.Params["variant"] != "shop" {
		t.Fatalf("key resolution = %+v, want shop-v2 view + variant param", res)
	}

	// Unknown key: no controller, zero resolution (strict).
	data, err = registry.ExecuteResolved(ctx, "shop", siteScopeTemplate, "nope", DocumentRequest{})
	if err != nil || data != nil {
		t.Fatalf("unknown key = %v, %v; want nil, nil", data, err)
	}
	if res := registry.ResolveFor("shop", siteScopeTemplate, "nope"); res.View != "" || res.Params != nil {
		t.Fatalf("unknown key resolution = %+v, want zero", res)
	}
	// Another site cannot use the shop-scoped key.
	data, err = registry.ExecuteResolved(ctx, "blog", siteScopeTemplate, "shop-v2", DocumentRequest{})
	if err != nil || data != nil {
		t.Fatalf("foreign site key = %v, %v; want nil, nil", data, err)
	}

	// Validation helper (document settings).
	if !registry.HasControllerKey("shop", "shop-v2") {
		t.Fatal("shop-v2 must validate for shop + template")
	}
	if registry.HasControllerKey("blog", "shop-v2") {
		t.Fatal("shop-v2 must not validate for blog")
	}
	// Cross-template: the key resolves regardless of the document's
	// template (controller assigned independently, like a document
	// controller action).
	data, err = registry.ExecuteResolved(ctx, "shop", "site/documents/other.html", "shop-v2", DocumentRequest{})
	if err != nil || data["marker"] != "shop-v2" {
		t.Fatalf("cross-template key = %v, %v; want shop-v2", data, err)
	}
	if registry.HasControllerKey("shop", "nope") {
		t.Fatal("unknown key must not validate")
	}

	// Listing: default-key entry plus the shop key; site scope wins
	// per key; other sites only see the global default.
	infos := registry.ControllersFor("shop", siteScopeTemplate)
	if len(infos) != 2 {
		t.Fatalf("shop controllers = %+v, want 2 entries", infos)
	}
	byKey := map[string]ControllerInfo{}
	for _, info := range infos {
		byKey[info.Key] = info
	}
	if def := byKey[siteScopeTemplate]; !def.Default || def.SiteKey != "" || !def.HasPage {
		t.Fatalf("default info = %+v, want global template default with page", def)
	}
	if keyed := byKey["shop-v2"]; keyed.Default || keyed.SiteKey != "shop" || keyed.Template != siteScopeTemplate {
		t.Fatalf("shop-v2 info = %+v, want shop-scoped non-default", keyed)
	}
	if blog := registry.ControllersFor("blog", siteScopeTemplate); len(blog) != 1 || blog[0].Key != siteScopeTemplate {
		t.Fatalf("blog controllers = %+v, want only the global default", blog)
	}
}

func TestRegistryControllerKeyValidation(t *testing.T) {
	controller := markerController("x")
	if _, err := NewRegistry([]Registration{
		{Template: siteScopeTemplate, Key: "a/b", Controller: controller},
	}); err == nil {
		t.Fatal("expected error for invalid controller key")
	}
	// One key, two templates in one scope: conflict.
	if _, err := NewRegistry([]Registration{
		{Template: siteScopeTemplate, Key: "shared", Controller: controller},
		{Template: "site/documents/other.html", Key: "shared", Controller: controller},
	}); err == nil {
		t.Fatal("expected conflicting-template error for shared key")
	}
	// Duplicate page slot under one key still collides.
	if _, err := NewRegistry([]Registration{
		{Template: siteScopeTemplate, Key: "shared", Controller: controller},
		{Template: siteScopeTemplate, Key: "shared", Controller: controller},
	}); err == nil {
		t.Fatal("expected duplicate page controller error")
	}
}
