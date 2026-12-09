package site

import (
	"context"
	"errors"
	"html/template"
	"testing"
)

func TestRenderletRegistry(t *testing.T) {
	wantError := errors.New("render failed")
	registry, err := NewRenderletRegistry([]RenderletRegistration{{
		Name: "recent-items",
		Controller: func(_ context.Context, request RenderletRequest) (template.HTML, error) {
			if request.Page.DocumentID != 17 || request.Page.Preview != true || request.Options["limit"] != 3 {
				t.Fatalf("unexpected request: %+v", request)
			}
			return `<ul><li>Registered result</li></ul>`, nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	result, err := registry.Execute(context.Background(), "recent-items", RenderletRequest{
		Page:    PageRequest{DocumentID: 17, Preview: true},
		Options: map[string]any{"limit": 3},
	})
	if err != nil || result != `<ul><li>Registered result</li></ul>` {
		t.Fatalf("renderlet result %q: %v", result, err)
	}
	if _, err := registry.Execute(context.Background(), "not-registered", RenderletRequest{}); err == nil {
		t.Fatal("unregistered renderlet must fail")
	}

	failing, err := NewRenderletRegistry([]RenderletRegistration{{
		Name: "failure",
		Controller: func(context.Context, RenderletRequest) (template.HTML, error) {
			return "", wantError
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := failing.Execute(context.Background(), "failure", RenderletRequest{}); !errors.Is(err, wantError) {
		t.Fatalf("controller error was lost: %v", err)
	}
}

func TestRenderletRegistryRejectsInvalidRegistrations(t *testing.T) {
	controller := func(context.Context, RenderletRequest) (template.HTML, error) { return "", nil }
	for _, registrations := range [][]RenderletRegistration{
		{{Name: "../handler", Controller: controller}},
		{{Name: "no-controller"}},
		{{Name: "duplicate", Controller: controller}, {Name: "duplicate", Controller: controller}},
	} {
		if _, err := NewRenderletRegistry(registrations); err == nil {
			t.Fatalf("accepted invalid registrations: %+v", registrations)
		}
	}
}
