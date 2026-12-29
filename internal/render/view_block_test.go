package render

import (
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestEditableBlock(t *testing.T) {
	rows := []core.DocumentEditable{{Name: "films", Type: "core/block", Data: []byte(`{"items":["b2","b1"]}`)}}
	opt := Options{"min": 1, "max": 1}
	public, err := testView(t, rows, false).Editable().Block("films", opt)
	if err != nil || len(public.Items) != 2 || public.Items[0].ID != "b2" || public.Controls != "" || public.Items[0].Start != "" {
		t.Fatalf("public: %+v %v", public, err)
	}
	view := testView(t, rows, true).Editable()
	block, err := view.Block("films", opt)
	if err != nil || len(block.Items) != 3 || !strings.Contains(string(block.Items[2].Start), "<template") {
		t.Fatalf("preview: %+v %v", block, err)
	}
	for _, attr := range []string{`data-tonkago-block-min="1"`, `data-tonkago-block-max="1"`} {
		if !strings.Contains(string(block.Controls), attr) {
			t.Errorf("missing %s: %s", attr, block.Controls)
		}
	}
	for _, bad := range []Options{{"min": -1}, {"max": "abc"}, {"min": 2, "max": 1}} {
		if _, err := view.Block("films", bad); err == nil {
			t.Errorf("invalid options accepted: %v", bad)
		}
	}
	empty, err := view.Block("new")
	if err != nil || strings.Contains(string(empty.Controls), "block-max") || len(empty.Items) != 1 {
		t.Fatalf("empty: %+v %v", empty, err)
	}
}
