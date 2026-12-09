package render

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/editables"
)

func TestSnippetRenderingAndCycles(t *testing.T) {
	engine, err := LoadTemplateEngine(fstest.MapFS{
		"site/pages/a.html": {Data: []byte(`{{define "content"}}A {{.Doc.Snippet "child"}}{{end}}`)},
		"site/pages/b.html": {Data: []byte(`{{define "content"}}<b>{{.Doc.Input "heading"}}</b>{{end}}`)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}

	row := func(name, id string) core.DocumentEditable {
		return core.DocumentEditable{Name: name, Type: core.EditableTypeSnippet, Data: json.RawMessage(`{"document_id":"` + id + `"}`)}
	}
	types, err := editables.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	root := NewDocumentView(context.Background(), []core.DocumentEditable{row("snip", "2"), row("also", "3")}, nil, types, nil, true, nil)
	docs := map[int64]*core.Document{
		2: {ID: 2, Type: core.DocumentTypeSnippet, Template: "site/pages/a.html"},
		3: {ID: 3, Type: core.DocumentTypeSnippet, Template: "site/pages/b.html"},
	}
	rows := map[int64][]core.DocumentEditable{
		2: {row("child", "3")},
		3: {{Name: "heading", Type: "input", Data: json.RawMessage(`{"text":"Embedded"}`)}},
	}
	loader := func(_ context.Context, id int64) (*core.Document, []core.DocumentEditable, error) {
		return docs[id], rows[id], nil
	}
	dynamic, err := PrepareSnippets(root, 1, engine, map[string]any{}, loader)
	if err != nil || !dynamic {
		t.Fatalf("prepare: dynamic=%t err=%v", dynamic, err)
	}
	output, err := root.Snippet("snip")
	if err != nil || !strings.Contains(string(output), `data-tonkago-type="core/snippet"`) ||
		!strings.Contains(string(output), `A <b>`) || !strings.Contains(string(output), "Embedded") {
		t.Fatalf("render: %q, %v", output, err)
	}
	rows[3] = []core.DocumentEditable{row("cycle", "2")}
	if _, err := PrepareSnippets(root, 1, engine, map[string]any{}, loader); err == nil || !strings.Contains(err.Error(), "recursive") {
		t.Fatalf("recursive snippet: %v", err)
	}
	denied := errors.New("access denied")
	if _, err := PrepareSnippets(root, 1, engine, map[string]any{}, func(context.Context, int64) (*core.Document, []core.DocumentEditable, error) {
		return nil, nil, denied
	}); !errors.Is(err, denied) {
		t.Fatalf("access error: %v", err)
	}
	docs[2].Type = core.DocumentTypePage
	if _, err := PrepareSnippets(root, 1, engine, map[string]any{}, loader); err == nil {
		t.Fatal("non-snippet target must fail")
	}
}

func TestRenderletUsesOnlyConfiguredRenderer(t *testing.T) {
	view := NewDocumentView(context.Background(), nil, nil, nil, nil, true, nil)
	if _, err := view.Renderlet("unconfigured"); err == nil {
		t.Fatal("missing renderer must fail")
	}
	view.SetRenderletRenderer(func(name string, options map[string]any) (template.HTML, error) {
		if name != "card" || options["limit"] != 2 {
			t.Fatalf("unexpected renderlet request: %s %+v", name, options)
		}
		return `<strong>registered</strong>`, nil
	})
	got, err := view.Renderlet("card", Options{"limit": 2})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `data-tonkago-type="core/renderlet"`) ||
		!strings.Contains(string(got), `<strong>registered</strong>`) {
		t.Fatalf("renderlet marker/output missing: %q", got)
	}
}
