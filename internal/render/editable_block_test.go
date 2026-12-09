package render

import (
	"bytes"
	"html/template"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

func TestBlockRendersScopedNestedEditables(t *testing.T) {
	view := testView(t, []core.DocumentEditable{
		row("sections", core.EditableTypeBlock, map[string]any{"items": []string{"first"}}),
		row("sections:first.heading", "input", map[string]any{"text": "Title"}),
	}, true)
	block, err := view.Block("sections")
	if err != nil {
		t.Fatal(err)
	}
	if len(block.Items) != 1 || block.Items[0].ID != "first" {
		t.Fatalf("block items = %#v", block.Items)
	}
	if !strings.Contains(string(block.Marker), `data-tonkago-type="core/block"`) {
		t.Fatalf("parent marker = %q", block.Marker)
	}
	if !strings.Contains(string(block.Items[0].Marker), `data-tonkago-block-item="first"`) {
		t.Fatalf("item marker = %q", block.Items[0].Marker)
	}
	if got := string(block.Items[0].Input("heading")); !strings.Contains(got, `data-tonkago-editable="sections:first.heading"`) {
		t.Fatalf("nested input marker = %q", got)
	}
}

func TestBlockTemplateAPI(t *testing.T) {
	view := testView(t, []core.DocumentEditable{
		row("sections", core.EditableTypeBlock, map[string]any{"items": []string{"first"}}),
		row("sections:first.heading", "input", map[string]any{"text": "Title"}),
	}, true)
	tmpl, err := template.New("block").Parse(`{{ $block := .Doc.Block "sections" }}{{ $block.Marker }}{{ range $block.Items }}{{ .Marker }}{{ .Input "heading" }}{{ end }}`)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := tmpl.Execute(&output, struct{ Doc *DocumentView }{Doc: view}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`data-tonkago-editable="sections"`,
		`data-tonkago-block-item="first"`,
		`data-tonkago-editable="sections:first.heading"`,
	} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("template output %q does not contain %q", output.String(), want)
		}
	}
}

func TestBlockRejectsWrongTypeAndMalformedData(t *testing.T) {
	for _, editable := range []core.DocumentEditable{
		row("sections", "input", map[string]any{"text": "no"}),
		row("sections", core.EditableTypeBlock, map[string]any{"items": []string{"same", "same"}}),
	} {
		view := testView(t, []core.DocumentEditable{editable}, true)
		if _, err := view.Block("sections"); err == nil {
			t.Errorf("Block with data %s succeeded", editable.Data)
		}
	}
}

func TestBlockMissingDataStartsWithEmptyItems(t *testing.T) {
	view := testView(t, nil, true)
	block, err := view.Block("sections")
	if err != nil {
		t.Fatal(err)
	}
	if len(block.Items) != 0 || !strings.Contains(string(block.Marker), `items&#34;:[]`) {
		t.Fatalf("empty block marker = %q", block.Marker)
	}
}
