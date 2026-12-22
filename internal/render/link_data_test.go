package render

import (
	"context"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/editables"
)

func TestLinkDataAndLinkedImage(t *testing.T) {
	types, err := editables.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	view := NewDocumentView(context.Background(), editableRows(
		row("cta", "link", map[string]any{
			"label": "Mehr", "target": "https://example.com/x", "window": "_blank",
			"title": "Titel", "parameters": "a=1", "anchor": "top",
		}),
		row("hero", "image", map[string]any{"asset_id": "7"}),
		row("bad", "link", map[string]any{"label": "X", "target": "javascript:alert(1)"}),
	), nil, types, func(id, preset string) string {
		return "/asset/" + id
	}, false, nil)
	view.SetAssetLookup(func(_ context.Context, id int64) (*core.Asset, error) {
		if id == 7 {
			return &core.Asset{ID: 7, Filename: "x.jpg", Path: "/x.jpg", Type: core.AssetTypeImage}, nil
		}
		return nil, nil
	})

	data := view.Editable().LinkData("cta")
	if data.Empty || data.URL != "https://example.com/x?a=1#top" || data.Text != "Mehr" ||
		data.Title != "Titel" || !data.Blank || data.Target != "_blank" || data.Rel != "noopener" ||
		data.Params != "a=1" || data.Anchor != "top" {
		t.Fatalf("LinkData = %+v", data)
	}
	if bad := view.Editable().LinkData("bad"); !bad.Empty {
		t.Fatalf("unsafe target not dropped: %+v", bad)
	}

	linked, err := view.Editable().LinkedImage("hero", "cta")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(linked), `<a href="https://example.com/x?a=1#top" target="_blank" rel="noopener" title="Titel">`) ||
		!strings.Contains(string(linked), "<img") {
		t.Fatalf("LinkedImage = %q", linked)
	}
	unwrapped, err := view.Editable().LinkedImage("hero", "bad")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(unwrapped), "<a href") {
		t.Fatalf("LinkedImage with empty link wrapped anyway: %q", unwrapped)
	}
}
