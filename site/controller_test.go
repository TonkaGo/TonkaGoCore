package site

import (
	"context"
	"errors"
	"net/url"
	"testing"
)

func TestRegistryValidation(t *testing.T) {
	controller := func(context.Context, DocumentRequest) (map[string]any, error) { return nil, nil }
	for _, registrations := range [][]Registration{
		{{Template: "site/documents/../other.html", Controller: controller}},
		{{Template: "site/emails/example.html", Controller: controller}},
		{{Template: "site/documents/example.html"}},
		{{Template: "site/documents/example.html", Controller: controller}, {Template: "site/documents/example.html", Controller: controller}},
	} {
		if _, err := NewRegistry(registrations); err == nil {
			t.Fatalf("expected registration error for %#v", registrations)
		}
	}
}

func TestRegistryExecute(t *testing.T) {
	expected := errors.New("controller error")
	registry, err := NewRegistry([]Registration{{
		Template: "site/documents/example.html",
		Controller: func(_ context.Context, request DocumentRequest) (map[string]any, error) {
			if request.Query.Get("error") != "" {
				return nil, expected
			}
			return map[string]any{"path": request.Path, "preview": request.Preview}, nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	result, err := registry.Execute(context.Background(), "site/documents/example.html", DocumentRequest{Path: "/example", Preview: true})
	if err != nil || result["path"] != "/example" || result["preview"] != true {
		t.Fatalf("execute = %#v, %v", result, err)
	}
	_, err = registry.Execute(context.Background(), "site/documents/example.html", DocumentRequest{Query: url.Values{"error": {"1"}}})
	if !errors.Is(err, expected) {
		t.Fatalf("error = %v", err)
	}
	if result, err = registry.Execute(context.Background(), "site/documents/other.html", DocumentRequest{}); err != nil || result != nil {
		t.Fatalf("unknown template = %#v, %v", result, err)
	}
}
