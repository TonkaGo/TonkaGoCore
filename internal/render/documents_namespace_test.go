package render

import (
	"context"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	editablesLoader "github.com/TonkaGo/TonkaGoCore/internal/editables"
)

func TestDocumentNamespaceResolvesAndLists(t *testing.T) {
	docs := map[int64]core.Document{
		1: {ID: 1, Key: "home", Path: "/", Type: core.DocumentTypeDocument, SeoTitle: "Start", Language: "de", Published: true},
		2: {ID: 2, Key: "about", Path: "/about", Type: core.DocumentTypeDocument, SeoTitle: "Über uns", Language: "de", Published: true},
		3: {ID: 3, Key: "team", Path: "/about/team", Type: core.DocumentTypeDocument, SeoTitle: "Team", Language: "de"},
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

func TestRelationEditableTemplateAccess(t *testing.T) {
	types, err := editablesLoader.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	view := NewDocumentView(context.Background(), editableRows(
		row("rel", "core/relation", map[string]any{
			"value": map[string]any{"type": "document", "id": 2},
		}),
		row("rels", "core/relations", map[string]any{
			"values": []any{
				map[string]any{"type": "document", "id": 2},
				map[string]any{"type": "asset", "id": 7},
			},
		}),
		row("areas:content", "block", map[string]any{"bricks": []any{
			map[string]any{"id": "b1", "type": "slider", "data": map[string]any{"folder_id": "15"}},
		}}),
	), nil, types, func(id, preset string) string {
		return "/asset/" + id
	}, false, nil)
	view.SetDocumentLookup(func(_ context.Context, id int64) (*core.Document, error) {
		if id == 2 {
			return &core.Document{ID: 2, Path: "/about", SeoTitle: "Über uns"}, nil
		}
		return nil, nil
	})
	view.SetAssetLookup(func(_ context.Context, id int64) (*core.Asset, error) {
		if id == 7 {
			return &core.Asset{ID: 7, Filename: "x.jpg", Path: "/x.jpg", Type: core.AssetTypeImage}, nil
		}
		return nil, nil
	})
	view.SetAssetByPath(func(_ context.Context, path string) (*core.Asset, error) {
		if path == "/x.jpg" {
			return &core.Asset{ID: 7, Filename: "x.jpg", Path: "/x.jpg", Type: core.AssetTypeImage}, nil
		}
		return nil, nil
	})
	// The backend no longer renders a relation link list publicly.
	if got := strings.TrimSpace(string(view.custom("core/relation", "rel"))); got != "" {
		t.Fatalf("relation public render = %q, want empty", got)
	}
	if got := strings.TrimSpace(string(view.custom("core/relations", "rels"))); got != "" {
		t.Fatalf("relations public render = %q, want empty", got)
	}
	// Single relation: direct access without a loop.
	ref, err := view.Editable().Relation("rel")
	if err != nil || ref == nil || ref.Path != "/about" || ref.Label != "Über uns" || ref.Document == nil {
		t.Fatalf("Relation() = %+v, %v", ref, err)
	}
	// Multiple relations: loopable resolved targets.
	refs, err := view.Editable().Relations("rels")
	if err != nil || len(refs) != 2 || refs[0].Type != "document" || refs[1].Type != "asset" || refs[1].Asset == nil {
		t.Fatalf("Relations() = %+v, %v", refs, err)
	}
	// Placed bricks are addressable by id for custom logic.
	brick, err := view.BrickByID("b1")
	if err != nil || brick == nil || brick.Type != "slider" || brick.Area != "content" || brick.Data["folder_id"] != "15" {
		t.Fatalf("BrickByID() = %+v, %v", brick, err)
	}
	// Assets resolve by id and by path.
	asset, err := view.Asset().ByID(7)
	if err != nil || asset == nil || asset.Path != "/x.jpg" {
		t.Fatalf("Asset.ByID() = %+v, %v", asset, err)
	}
	byPath, err := view.Asset().ByPath("/x.jpg")
	if err != nil || byPath == nil || byPath.ID != 7 {
		t.Fatalf("Asset.ByPath() = %+v, %v", byPath, err)
	}
}

func TestDocumentSnippet(t *testing.T) {
	v := testView(t, nil, true)
	v.SetDocumentLookup(func(_ context.Context, id int64) (*core.Document, error) {
		switch id {
		case 1:
			return &core.Document{ID: id, Key: "legal", Type: core.DocumentTypeSnippet}, nil
		case 2:
			return &core.Document{ID: id, Type: core.DocumentTypeDocument}, nil
		default:
			return nil, core.ErrNotFound
		}
	})
	if got := v.Document().Snippet(1); got != "" {
		t.Fatalf("missing resolver: %s", got)
	}
	calls := 0
	v.SetSnippetResolver(func(_ context.Context, kind string, id int64) (string, bool, error) {
		calls++
		if kind != "document" || id != 1 {
			t.Fatalf("unexpected target %s/%d", kind, id)
		}
		return "<p>Footer</p>", true, nil
	})
	for _, id := range []any{nil, 0, "bad", 2, 3, (*PropertyValue)(nil), &PropertyValue{Type: "asset", ID: 1}, &PropertyValue{Type: "document", ID: 2}} {
		if got := v.Document().Snippet(id); got != "" {
			t.Errorf("unexpected result for %v: %s", id, got)
		}
	}
	for _, tc := range []struct {
		target any
		name   string
	}{
		{int64(1), "legal"},
		{&PropertyValue{Type: "document", ID: 1, Key: `footer"tag`}, "footer&#34;tag"},
	} {
		want := `<div data-tonkago-editable="` + tc.name + `" data-tonkago-type="core/snippet" data-tonkago-fixed-snippet="true" data-tonkago-value="1"><p>Footer</p></div>`
		if got := v.Document().Snippet(tc.target); string(got) != want {
			t.Fatalf("editor marker %s", got)
		}
	}
	if calls != 2 {
		t.Fatalf("unexpected render count %d", calls)
	}
	v.editmode = false
	if got := v.Document().Snippet(1); got != "<p>Footer</p>" {
		t.Fatalf("public markup %s", got)
	}
	v.editmode = true
	v.SetSnippetResolver(func(context.Context, string, int64) (string, bool, error) { return "partial", false, core.ErrNotFound })
	if got := v.Document().Snippet(1); got != "" {
		t.Fatalf("error exposed %s", got)
	}
}
