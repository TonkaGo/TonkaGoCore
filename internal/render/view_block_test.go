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

func TestEditableBlockItemScope(t *testing.T) {
	rows := []core.DocumentEditable{
		{Name: "films", Type: "core/block", Data: []byte(`{"items":["a","b"]}`)},
		{Name: "films.a.title", Type: "input", Data: []byte(`{"text":"First"}`)},
		{Name: "films.b.title", Type: "input", Data: []byte(`{"text":"Second"}`)},
		{Name: "films.b.scenes", Type: "core/block", Data: []byte(`{"items":["s1"]}`)},
		{Name: "films.b.scenes.s1.text", Type: "input", Data: []byte(`{"text":"Nested"}`)},
	}
	films, err := testView(t, rows, false).Editable().Block("films")
	if err != nil || len(films.Items) != 2 {
		t.Fatalf("films: %+v %v", films, err)
	}
	for i, want := range []string{"First", "Second"} {
		if got := string(films.Items[i].Editable.Input("title")); !strings.Contains(got, want) {
			t.Errorf("item %d: %q", i, got)
		}
	}
	scenes, err := films.Items[1].Editable.Block("scenes")
	if err != nil || len(scenes.Items) != 1 || !strings.Contains(string(scenes.Items[0].Editable.Input("text")), "Nested") {
		t.Fatalf("nested: %+v %v", scenes, err)
	}
	if _, err := films.Items[0].Editable.Area("content"); err == nil {
		t.Error("area inside a block accepted")
	}

	// Every level has its own placeholder for new items.
	films, err = testView(t, rows, true).Editable().Block("films", Options{"label": `"Film"`})
	if err != nil || !strings.Contains(string(films.Controls), `data-tonkago-block-label="&#34;Film&#34;"`) {
		t.Fatalf("label: %s %v", films.Controls, err)
	}
	scenes, err = films.Items[2].Editable.Block("scenes")
	if err != nil {
		t.Fatal(err)
	}
	if got := string(scenes.Items[0].Editable.Input("text")); !strings.Contains(got, `data-tonkago-editable="films.@block0@.scenes.@block1@.text"`) {
		t.Errorf("nested placeholder: %s", got)
	}
}
