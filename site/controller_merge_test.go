package site

import (
	"context"
	"testing"
)

// Page and form controllers register independently: form-only and
// page-only registrations for the same (site, template) merge, and
// a site-scoped form combines with the global page controller.
func TestRegistryFormOnlyAndMerge(t *testing.T) {
	registry, err := NewRegistry([]Registration{
		{Template: siteScopeTemplate, Form: markerForm("global-form")},
		{Template: siteScopeTemplate, Controller: markerController("global-page")},
		{SiteKey: "shop", Template: siteScopeTemplate, Form: markerForm("shop-form")},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	if !registry.HasControllers() || !registry.HasForms() {
		t.Fatal("expected page and form controllers after merge")
	}
	// Global page serves every site; the shop form is site-scoped.
	data, err := registry.ExecuteFor(ctx, "shop", siteScopeTemplate, DocumentRequest{})
	if err != nil || data["marker"] != "global-page" {
		t.Fatalf("shop page = %v, %v; want global-page", data, err)
	}
	shopForm, err := registry.ExecuteFormFor(ctx, "shop", siteScopeTemplate, DocumentFormRequest{})
	if err != nil || shopForm.Flash != "shop-form" {
		t.Fatalf("shop form = %+v, %v; want shop-form", shopForm, err)
	}
	otherForm, err := registry.ExecuteFormFor(ctx, "other", siteScopeTemplate, DocumentFormRequest{})
	if err != nil || otherForm.Flash != "global-form" {
		t.Fatalf("other form = %+v, %v; want global-form", otherForm, err)
	}
}

func TestRegistryMergeDuplicates(t *testing.T) {
	page := markerController("p")
	form := markerForm("f")
	// Two page controllers for one scope still collide.
	if _, err := NewRegistry([]Registration{
		{Template: siteScopeTemplate, Controller: page},
		{Template: siteScopeTemplate, Controller: page},
	}); err == nil {
		t.Fatal("expected duplicate page controller error")
	}
	// Two form controllers for one scope collide as well.
	if _, err := NewRegistry([]Registration{
		{Template: siteScopeTemplate, Form: form},
		{Template: siteScopeTemplate, Form: form},
	}); err == nil {
		t.Fatal("expected duplicate form controller error")
	}
	// Neither page nor form stays invalid.
	if _, err := NewRegistry([]Registration{
		{Template: siteScopeTemplate},
	}); err == nil {
		t.Fatal("expected error for registration without any controller")
	}
}
