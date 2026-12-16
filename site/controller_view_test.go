package site

import (
	"context"
	"testing"
)

func TestRegistryFixedViewAndParams(t *testing.T) {
	var pageParams, formParams map[string]any
	capturePage := func(_ context.Context, request DocumentRequest) (map[string]any, error) {
		pageParams = request.Params
		return map[string]any{"ok": true}, nil
	}
	captureForm := func(_ context.Context, request DocumentFormRequest) (FormResult, error) {
		formParams = request.Params
		return FormResult{}, nil
	}
	registry, err := NewRegistry([]Registration{
		{Template: siteScopeTemplate, Controller: capturePage, View: "site/documents/global.html", Layout: "site/layouts/global.html", Params: map[string]any{"a": 1, "b": 1}},
		{SiteKey: "shop", Template: siteScopeTemplate, Form: captureForm, View: "site/documents/shop.html", Params: map[string]any{"b": 2, "c": 3}},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	shop := registry.Resolve("shop", siteScopeTemplate)
	if shop.View != "site/documents/shop.html" {
		t.Errorf("shop view = %q, want site/documents/shop.html", shop.View)
	}
	if shop.Layout != "site/layouts/global.html" {
		t.Errorf("shop layout = %q, want global fallback", shop.Layout)
	}
	if len(shop.Params) != 3 || shop.Params["a"] != 1 || shop.Params["b"] != 2 || shop.Params["c"] != 3 {
		t.Errorf("shop params = %v, want merged a=1 b=2 c=3", shop.Params)
	}

	other := registry.Resolve("other", siteScopeTemplate)
	if other.View != "site/documents/global.html" || other.Layout != "site/layouts/global.html" {
		t.Errorf("other resolution = %+v, want global view/layout", other)
	}
	if len(other.Params) != 2 || other.Params["a"] != 1 || other.Params["b"] != 1 {
		t.Errorf("other params = %v, want a=1 b=1", other.Params)
	}

	// Fixed params reach the controller; runtime params win on
	// collisions, the form controller sees the merged fixed set.
	if _, err := registry.ExecuteFor(ctx, "shop", siteScopeTemplate, DocumentRequest{Params: map[string]any{"b": 99}}); err != nil {
		t.Fatal(err)
	}
	if pageParams["b"] != 99 || pageParams["a"] != 1 || pageParams["c"] != 3 {
		t.Errorf("page params = %v, want merged with runtime b=99", pageParams)
	}
	if _, err := registry.ExecuteFormFor(ctx, "shop", siteScopeTemplate, DocumentFormRequest{}); err != nil {
		t.Fatal(err)
	}
	if formParams["c"] != 3 || formParams["a"] != 1 {
		t.Errorf("form params = %v, want merged fixed params", formParams)
	}

	// A nil registry resolves the zero value (renderers stay safe).
	var nilRegistry *Registry
	if res := nilRegistry.Resolve("shop", siteScopeTemplate); res.View != "" || res.Layout != "" || res.Params != nil {
		t.Errorf("nil registry resolution = %+v, want zero", res)
	}
}

func TestRegistryViewValidation(t *testing.T) {
	controller := markerController("x")
	for _, reg := range []Registration{
		{Template: siteScopeTemplate, Controller: controller, View: "../evil.html"},
		{Template: siteScopeTemplate, Controller: controller, View: "site/documents/noext"},
		{Template: siteScopeTemplate, Controller: controller, Layout: "/abs/layout.html"},
	} {
		if _, err := NewRegistry([]Registration{reg}); err == nil {
			t.Fatalf("expected error for view/layout of %+v", reg)
		}
	}
	// Conflicting views in one scope are rejected; repeating the
	// same view across page/form registrations merges fine.
	if _, err := NewRegistry([]Registration{
		{Template: siteScopeTemplate, Controller: controller, View: "site/documents/a.html"},
		{Template: siteScopeTemplate, Form: markerForm("f"), View: "site/documents/b.html"},
	}); err == nil {
		t.Fatal("expected conflicting view error")
	}
	if _, err := NewRegistry([]Registration{
		{Template: siteScopeTemplate, Controller: controller, View: "site/documents/a.html"},
		{Template: siteScopeTemplate, Form: markerForm("f"), View: "site/documents/a.html"},
	}); err != nil {
		t.Fatalf("same view merge: %v", err)
	}
}
