package render

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	editablesLoader "github.com/tonkago/tonkago/internal/editables"
)

func editableRows(rows ...core.DocumentEditable) []core.DocumentEditable {
	return rows
}

func row(name, typ string, data any) core.DocumentEditable {
	encoded, err := json.Marshal(data)
	if err != nil {
		panic(err)
	}
	return core.DocumentEditable{Name: name, Type: typ, Data: encoded}
}

func testView(t *testing.T, editables []core.DocumentEditable, editmode bool) *DocumentView {
	t.Helper()
	// Bricks are folder extensions (TonkaGoBricks): the tests write a
	// minimal headline brick into the brick dir instead of seeding.
	dir := t.TempDir()
	folder := filepath.Join(dir, "headline")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "brick.json"),
		[]byte(`{"key":"headline","label":"Headline","fields":[{"name":"text","type":"input"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "render.html"),
		[]byte(`<h2>{{ .text }}</h2>`), 0o644); err != nil {
		t.Fatal(err)
	}
	bricksReg, err := editablesLoader.LoadAreaBricks(dir)
	if err != nil {
		t.Fatal(err)
	}
	types, err := editablesLoader.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	return NewDocumentView(context.Background(), editables, bricksReg, types, func(assetID, thumbnail string) string {
		if thumbnail == "" {
			return "/assets/" + assetID
		}
		return "/thumb/" + thumbnail + "/" + assetID
	}, editmode, nil)
}

func TestInputRendersStoredValue(t *testing.T) {
	view := testView(t, editableRows(row("headline", "input", map[string]any{"text": "Willkommen"})), false)
	got := string(view.Input("headline"))
	if !contains(got, "Willkommen") {
		t.Fatalf("input = %q", got)
	}
	if missing := string(view.Input("other")); missing != "" {
		t.Fatalf("unset input = %q", missing)
	}
}

func TestInputEditmodeMarker(t *testing.T) {
	view := testView(t, editableRows(row("headline", "input", map[string]any{"text": "Titel"})), true)
	got := string(view.Input("headline", Options{"placeholder": "Überschrift eingeben..."}))
	for _, want := range []string{
		`data-tonkago-editable="headline"`,
		`data-tonkago-type="input"`,
		`data-tonkago-value="Titel"`,
		`data-tonkago-placeholder="Überschrift eingeben..."`,
	} {
		if !contains(got, want) {
			t.Fatalf("marker missing %q in %q", want, got)
		}
	}
}

func TestImageThumbnailOption(t *testing.T) {
	view := testView(t, editableRows(row("teaser_image", "image", map[string]any{"asset_id": "7", "caption": "Alt"})), false)
	got := string(view.Image("teaser_image", Options{"thumbnail": "content"}))
	if !contains(got, `src="/thumb/content/7"`) {
		t.Fatalf("thumbnail URL missing: %q", got)
	}
	if !contains(got, `alt="Alt"`) {
		t.Fatalf("caption missing: %q", got)
	}
	// Editmode carries the drop hint and the asset id.
	edit := testView(t, editableRows(row("teaser_image", "image", map[string]any{"asset_id": "7"})), true)
	marked := string(edit.Image("teaser_image", Options{"title": "Bild hierher ziehen"}))
	if !contains(marked, `data-tonkago-hint="Bild hierher ziehen"`) || !contains(marked, `data-tonkago-value="7"`) {
		t.Fatalf("editmode image = %q", marked)
	}
}

func TestLinkClassOption(t *testing.T) {
	view := testView(t, editableRows(row("cta_link", "link", map[string]any{"label": "Jetzt starten", "target": "/start"})), false)
	got := string(view.Link("cta_link", Options{"class": "btn btn-primary"}))
	if !contains(got, `class="btn btn-primary"`) || !contains(got, `href="/start"`) {
		t.Fatalf("link = %q", got)
	}
	edit := testView(t, editableRows(row("cta_link", "link", map[string]any{"label": "Los", "target": `/_tonkago/document/7?a=1&b=2`})), true)
	marker := string(edit.Link("cta_link"))
	if !contains(marker, `data-tonkago-value="Los"`) || !contains(marker, `data-tonkago-target="/_tonkago/document/7?a=1&amp;b=2"`) {
		t.Fatalf("link marker = %q", marker)
	}
}

func TestSelectStoreAndValue(t *testing.T) {
	editables := editableRows(row("bg_color", "select", map[string]any{"text": "gray"}))
	edit := testView(t, editables, true)
	store := []any{
		[]any{"white", "Weißer Hintergrund"},
		[]any{"gray", "Grauer Hintergrund"},
	}
	got := string(edit.Select("bg_color", Options{"store": store, "defaultValue": "white"}))
	if !contains(got, `data-tonkago-type="select"`) || !contains(got, `<option value="gray" selected>`) {
		t.Fatalf("select editmode = %q", got)
	}
	// Frontend renders nothing; the value is read separately.
	public := testView(t, editables, false)
	if rendered := string(public.Select("bg_color", Options{"store": store})); rendered != "" {
		t.Fatalf("public select = %q", rendered)
	}
	if value := public.Value("bg_color"); value != "gray" {
		t.Fatalf("value = %v", value)
	}
	// Unset select uses the default value in editmode.
	fresh := testView(t, nil, true)
	if rendered := string(fresh.Select("bg_color", Options{"store": store, "defaultValue": "white"})); !contains(rendered, `<option value="white" selected>`) {
		t.Fatalf("default select = %q", rendered)
	}
}

func TestAreaBricksAndMarkers(t *testing.T) {
	view := testView(t, editableRows(
		row("areas:content", "block", map[string]any{"bricks": []any{
			map[string]any{"id": "b1", "type": "headline", "data": map[string]any{"text": "Hallo"}},
		}}),
	), true)
	got := string(view.Area("content"))
	for _, want := range []string{
		`class="tonkago-area" data-area="content"`,
		`class="tonkago-brick" data-brick-type="headline"`,
		"<h2>Hallo</h2>",
	} {
		if !contains(got, want) {
			t.Fatalf("area missing %q in %q", want, got)
		}
	}
	// Public: plain HTML, no markers.
	public := testView(t, view.editablesAsRows(), false)
	rendered := string(public.Area("content"))
	if contains(rendered, "tonkago-area\"") || contains(rendered, "data-area=") {
		t.Fatalf("public area leaked markers: %q", rendered)
	}
}

func TestLegacyDoubleEncodedRows(t *testing.T) {
	view := testView(t, editableRows(core.DocumentEditable{
		Name: "headline",
		Type: "input",
		Data: json.RawMessage(`"{\"text\":{\"escaped\":false}}".replace`),
	}), false)
	_ = view // broken legacy rows render empty without panicking

	double, _ := json.Marshal(`{"text":"Alt"}`)
	view2 := testView(t, editableRows(core.DocumentEditable{Name: "headline", Type: "input", Data: double}), false)
	if got := string(view2.Input("headline")); !contains(got, "Alt") {
		t.Fatalf("legacy input = %q", got)
	}
}

func (v *DocumentView) editablesAsRows() []core.DocumentEditable {
	rows := make([]core.DocumentEditable, 0, len(v.editables))
	for _, editable := range v.editables {
		rows = append(rows, editable)
	}
	return rows
}

func contains(haystack, needle string) bool {
	return strings.Contains(haystack, needle)
}
