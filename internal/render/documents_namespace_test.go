package render

import (
	"context"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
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
