package render

import (
	"context"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	editablesLoader "github.com/tonkago/tonkago/internal/editables"
)

func TestDocumentNamespaceResolvesAndLists(t *testing.T) {
	docs := map[int64]core.Document{
		1: {ID: 1, Key: "home", Path: "/", Type: core.DocumentTypePage, SeoTitle: "Start", Language: "de", Published: true},
		2: {ID: 2, Key: "about", Path: "/about", Type: core.DocumentTypePage, SeoTitle: "Über uns", Language: "de", Published: true},
		3: {ID: 3, Key: "team", Path: "/about/team", Type: core.DocumentTypePage, SeoTitle: "Team", Language: "de"},
	}
	children := map[int64][]core.Document{
		1: {docs[2]},
		2: {docs[3]},
	}
	view := NewDocumentView(context.Background(), nil, nil, nil, func(id, preset string) string { return "/asset/" + id }, false, nil)
	view.SetDocumentLookup(func(_ context.Context, id int64) (*core.Document, error) {
		if doc, ok := docs[id]; ok {
			return &doc, nil
		}
		return nil, nil
	})
	view.SetDocumentByPath(func(_ context.Context, path string) (*core.Document, error) {
		for _, doc := range docs {
			if doc.Path == path {
				return &doc, nil
			}
		}
		return nil, nil
	})
	view.SetDocumentChildren(func(_ context.Context, parentID int64) ([]core.Document, error) {
		return children[parentID], nil
	})

	if got := view.Document().ByID(2); got == nil || got.Path != "/about" || got.Title != "Über uns" {
		t.Fatalf("ByID = %+v", got)
	}
	if got := view.Document().ByID(99); got != nil {
		t.Fatalf("ByID missing = %+v, want nil", got)
	}
	if got := view.Document().ByPath("/about/team"); got == nil || got.ID != 3 {
		t.Fatalf("ByPath = %+v", got)
	}
	if got := view.Document().Children(1); len(got) != 1 || got[0].ID != 2 {
		t.Fatalf("Children = %+v", got)
	}
	if got := view.Document().Descendants(1); len(got) != 2 || got[0].ID != 2 || got[1].ID != 3 {
		t.Fatalf("Descendants = %+v", got)
	}
}

func TestSnippetResolverRendersTargetAndDegrades(t *testing.T) {
	types, err := editablesLoader.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	view := NewDocumentView(context.Background(), editableRows(row("teaser", "core/snippet", map[string]any{"document_id": "7"})), nil, types, func(id, preset string) string {
		return "/asset/" + id
	}, false, nil)
	view.SetSnippetResolver(func(_ context.Context, kind string, id int64) (string, bool, error) {
		if kind == "document" && id == 7 {
			return "<p>SnippetBody</p>", true, nil
		}
		return "", false, nil
	})
	if got := string(view.custom("core/snippet", "teaser")); got != "<p>SnippetBody</p>" {
		t.Fatalf("snippet render = %q, want resolved HTML", got)
	}

	missing := NewDocumentView(context.Background(), editableRows(row("teaser", "core/snippet", map[string]any{"document_id": "8"})), nil, types, func(id, preset string) string {
		return "/asset/" + id
	}, false, nil)
	missing.SetSnippetResolver(view.snippetResolver)
	if got := string(missing.custom("core/snippet", "teaser")); strings.TrimSpace(got) != "" {
		t.Fatalf("missing snippet public render = %q, want empty", got)
	}
}

func TestRelationEditableRendersResolvedLink(t *testing.T) {
	types, err := editablesLoader.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	view := NewDocumentView(context.Background(), editableRows(row("rel", "core/relation", map[string]any{
		"value": map[string]any{"type": "document", "id": 2},
	})), nil, types, func(id, preset string) string {
		return "/asset/" + id
	}, false, nil)
	view.SetDocumentLookup(func(_ context.Context, id int64) (*core.Document, error) {
		if id == 2 {
			return &core.Document{ID: 2, Path: "/about", SeoTitle: "Über uns"}, nil
		}
		return nil, nil
	})
	got := string(view.custom("core/relation", "rel"))
	if !strings.Contains(got, `href="/about"`) || !strings.Contains(got, ">Über uns<") {
		t.Fatalf("relation render = %q, want resolved document link", got)
	}
}
