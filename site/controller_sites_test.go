package site

import (
	"context"
	"testing"
)

const siteScopeTemplate = "site/documents/example.html"

func markerController(marker string) DocumentController {
	return func(context.Context, DocumentRequest) (map[string]any, error) {
		return map[string]any{"marker": marker}, nil
	}
}

func markerForm(marker string) DocumentFormController {
	return func(context.Context, DocumentFormRequest) (FormResult, error) {
		return FormResult{Flash: marker}, nil
	}
}

func TestRegistrySiteScope(t *testing.T) {
	registry, err := NewRegistry([]Registration{
		{Template: siteScopeTemplate, Controller: markerController("global"), Form: markerForm("global-form")},
		{SiteKey: "shop", Template: siteScopeTemplate, Controller: markerController("shop"), Form: markerForm("shop-form")},
		{SiteKey: "blog", Template: "site/documents/blog.html", Controller: markerController("blog")},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	for _, tc := range []struct{ siteKey, want string }{
		{"shop", "shop"},
		{"other", "global"},
		{"", "global"},
		{" shop ", "shop"},
	} {
		data, err := registry.ExecuteFor(ctx, tc.siteKey, siteScopeTemplate, DocumentRequest{})
		if err != nil {
			t.Fatalf("site %q: %v", tc.siteKey, err)
		}
		if data["marker"] != tc.want {
			t.Errorf("site %q marker = %v, want %s", tc.siteKey, data["marker"], tc.want)
		}
	}

	// Legacy Execute stays global.
	data, err := registry.Execute(ctx, siteScopeTemplate, DocumentRequest{})
	if err != nil || data["marker"] != "global" {
		t.Fatalf("legacy Execute = %v, %v; want global", data, err)
	}

	// Site-only template: other sites get no controller (no fallback
	// to a different site's registration).
	if data, err := registry.ExecuteFor(ctx, "shop", "site/documents/blog.html", DocumentRequest{}); err != nil || data != nil {
		t.Fatalf("blog on shop = %v, %v; want nil, nil", data, err)
	}
	if data, err := registry.ExecuteFor(ctx, "blog", "site/documents/blog.html", DocumentRequest{}); err != nil || data["marker"] != "blog" {
		t.Fatalf("blog on blog = %v, %v; want blog marker", data, err)
	}

	// Forms follow the same scope with global fallback.
	if !registry.HasFormFor("shop", siteScopeTemplate) || !registry.HasFormFor("other", siteScopeTemplate) {
		t.Fatal("expected form for shop (scoped) and other (global fallback)")
	}
	if registry.HasFormFor("shop", "site/documents/blog.html") {
		t.Fatal("blog template must not report a form")
	}
	shopForm, err := registry.ExecuteFormFor(ctx, "shop", siteScopeTemplate, DocumentFormRequest{})
	if err != nil || shopForm.Flash != "shop-form" {
		t.Fatalf("shop form = %+v, %v; want Flash shop-form", shopForm, err)
	}
	otherForm, err := registry.ExecuteFormFor(ctx, "other", siteScopeTemplate, DocumentFormRequest{})
	if err != nil || otherForm.Flash != "global-form" {
		t.Fatalf("other form = %+v, %v; want Flash global-form", otherForm, err)
	}
}

func TestRegistrySiteScopeValidation(t *testing.T) {
	controller := markerController("x")
	// Duplicate within one scope is rejected; the same template in
	// different scopes is fine (covered by TestRegistrySiteScope).
	if _, err := NewRegistry([]Registration{
		{SiteKey: "shop", Template: siteScopeTemplate, Controller: controller},
		{SiteKey: "shop", Template: siteScopeTemplate, Controller: controller},
	}); err == nil {
		t.Fatal("expected duplicate registration error for site shop")
	}
	for _, key := range []string{"a/b", "..", "a\\b"} {
		if _, err := NewRegistry([]Registration{
			{SiteKey: key, Template: siteScopeTemplate, Controller: controller},
		}); err == nil {
			t.Fatalf("site key %q: expected registration error", key)
		}
	}
}
