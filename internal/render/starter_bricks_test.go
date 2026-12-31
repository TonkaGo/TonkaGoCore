package render

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	loader "github.com/TonkaGo/TonkaGoCore/internal/editables"
)

func TestStarterBrickCompatibility(t *testing.T) {
	registry, err := loader.LoadAreaBricks(starterBricks(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	for kind, marker := range map[string]string{
		"headline": "Sample", "text": "Sample", "richtext": "Sample", "wysiwyg": "Sample",
		"grid": "Column C", "link": "Example", "button": "Example", "gallery": "/21", "slider": "/21", "image": "/21", "video": "<video",
	} {
		for _, editing := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/edit=%t", kind, editing), func(t *testing.T) {
				fields := map[string]any{"text": "Sample"}
				switch kind {
				case "gallery", "slider":
					fields = map[string]any{"asset_ids": []any{"21", "22"}}
				case "link", "button":
					fields = map[string]any{"label": "Example", "target": "https://example.com/"}
					if kind == "button" {
						fields = map[string]any{"label": fields}
					}
				case "grid":
					fields = map[string]any{"col_1": "Column A", "col_2": "Column B", "col_3": "Column C", "layout": "1-3"}
				case "image", "video":
					fields = map[string]any{"asset_id": "21"}
				}
				data := row("areas:content", "block", map[string]any{"bricks": []any{map[string]any{"id": "test", "type": kind, "data": fields}}})
				view := testView(t, editableRows(data), editing)
				view.bricks = registry
				view.SetAssetLookup(func(_ context.Context, id int64) (*core.Asset, error) { return &core.Asset{ID: id}, nil })
				out, err := view.area("content")
				if err != nil || !strings.Contains(string(out), marker) || strings.Contains(string(out), "<nil>") {
					t.Fatalf("output %s, error %v", out, err)
				}
				if !editing && strings.Contains(string(out), "data-tonkago-editable=") {
					t.Fatal("editor marker in public response")
				}
			})
		}
	}
}
