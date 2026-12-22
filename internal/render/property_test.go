package render

import (
	"context"
	"html/template"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestPropertyFolderChildren(t *testing.T) {
	view := NewDocumentView(context.Background(), nil, nil, nil, func(assetID, thumbnail string) string {
		return "/asset/" + assetID
	}, false, nil)
	view.SetPropertyResolver(func(_ context.Context, key string) (*PropertyValue, error) {
		if key != "gallery" {
			return nil, nil
		}
		return &PropertyValue{
			Key: "gallery", Type: "asset", Data: "7", ID: 7, IsFolder: true, Path: "/gallery",
			Children: []PropertyChild{
				{ID: 1, Key: "a.jpg", Path: "/gallery/a.jpg", Type: "image"},
				{ID: 2, Key: "b.jpg", Path: "/gallery/b.jpg", Type: "image"},
			},
		}, nil
	})

	value, err := view.property("gallery")
	if err != nil {
		t.Fatalf("property: %v", err)
	}
	if value == nil || !value.IsFolder || len(value.Children) != 2 {
		t.Fatalf("value = %+v", value)
	}
	if value.Children[1].Path != "/gallery/b.jpg" {
		t.Fatalf("child path = %q", value.Children[1].Path)
	}
}

func TestPropertyMissingResolver(t *testing.T) {
	view := NewDocumentView(context.Background(), nil, nil, nil, nil, false, nil)
	if _, err := view.property("x"); err == nil {
		t.Fatal("expected error without resolver")
	}
}

var _ = core.ElementProperty{}

func TestNavigationFromDocumentProperty(t *testing.T) {
	view := testView(t, nil, false)
	prop := &PropertyValue{Type: "document", Key: "menu_root", ID: 41, Path: "/company"}
	view.SetPropertyResolver(func(_ context.Context, key string) (*PropertyValue, error) {
		if key != "menu_root" {
			t.Fatal(key)
		}
		return prop, nil
	})
	view.SetDocumentChildren(func(_ context.Context, id int64) ([]core.Document, error) {
		if id != 41 {
			t.Fatal(id)
		}
		return []core.Document{
			{Path: "/company/about", Type: "document", NavName: "About & team", Published: true},
			{Path: "/company/contact", Type: "document", SeoTitle: "Contact", Published: true},
			{Path: "/company/draft", Type: "document"},
			{Path: "/company/emails", Type: "email", Published: true},
		}, nil
	})
	tmpl := template.Must(template.New("menu").Parse(`{{ with .Doc.Property "menu_root" }}
  {{ if and (eq .Type "document") .Path }}
    <nav>
      {{ range $.Doc.Document.Children .ID }}
        {{ if and .Published (eq .Type "document") }}
          <a href="{{ .Path }}">{{ or .NavName .Title .Key }}</a>
        {{ end }}
      {{ end }}
    </nav>
  {{ end }}
{{ end }}`))
	render := func() string {
		var out strings.Builder
		if err := tmpl.Execute(&out, map[string]any{"Doc": view}); err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(out.String()), " ")
	}
	if got := render(); got != `<nav> <a href="/company/about">About &amp; team</a> <a href="/company/contact">Contact</a> </nav>` {
		t.Fatal(got)
	}
	prop.Path = ""
	if got := render(); got != "" {
		t.Fatal(got)
	}
	prop = nil
	if got := render(); got != "" {
		t.Fatal(got)
	}
}
