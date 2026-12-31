package editables

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBrickWysiwygToolbarManifest(t *testing.T) {
	dir := t.TempDir()
	writeBrick(t, dir, "text", `{"key":"text","fields":[{"name":"body","type":"wysiwyg","toolbar":["bold","link"]},{"name":"plain","type":"wysiwyg","toolbar":[]},{"name":"default","type":"wysiwyg"}]}`, `<p>{{ .body }}</p>`)
	registry, err := LoadAreaBricks(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	brick, ok := registry.Type("text")
	if !ok {
		t.Fatal("brick not registered")
	}
	encoded, err := json.Marshal(brick)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"toolbar":["bold","link"]`, `"toolbar":[]`} {
		if !strings.Contains(string(encoded), want) {
			t.Fatalf("manifest missing %s: %s", want, encoded)
		}
	}
	if brick.Fields[2].Toolbar != nil {
		t.Fatal("unconfigured field should retain default toolbar")
	}
}

func writeBrick(t *testing.T, dir, key, manifest, view string) {
	t.Helper()
	folder := filepath.Join(dir, key)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "brick.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "render.html"), []byte(view), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadAreaBricksFromDisk(t *testing.T) {
	dir := t.TempDir()
	writeBrick(t, dir, "teaser", `{"key":"teaser","label":"Teaser","fields":[{"name":"text","type":"input"}]}`, `<h3>{{ .text }}</h3>`)

	registry, err := LoadAreaBricks(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(registry.Types()); got != 1 {
		t.Fatalf("types = %d, want 1", got)
	}
	out := registry.Render("teaser", map[string]any{"text": "Hallo"}, nil)
	if out != "<h3>Hallo</h3>" {
		t.Fatalf("render = %q", out)
	}
	// Unknown types render empty.
	if out := registry.Render("missing", nil, nil); out != "" {
		t.Fatalf("unknown render = %q", out)
	}
}

func TestLoadAreaBricksSkipsBrokenFolders(t *testing.T) {
	dir := t.TempDir()
	writeBrick(t, dir, "good", `{"key":"good","label":"Ok","fields":[{"name":"text","type":"input"}]}`, `<p>{{ .text }}</p>`)
	writeBrick(t, dir, "badjson", `{"key": `, `<p>x</p>`)
	writeBrick(t, dir, "badview", `{"key":"badview","label":"x","fields":[{"name":"text","type":"input"}]}`, `{{ broken`)
	// "noview": manifest without a render.html at all.
	if err := os.MkdirAll(filepath.Join(dir, "noview"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "noview", "brick.json"),
		[]byte(`{"key":"noview","label":"x","fields":[{"name":"text","type":"input"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	writeBrick(t, dir, "UPPER", `{"key":"UPPER","label":"x","fields":[{"name":"text","type":"input"}]}`, `<p>x</p>`)

	registry, err := LoadAreaBricks(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(registry.Types()); got != 1 {
		t.Fatalf("types = %d, want only 'good'", got)
	}
}

func TestEditablesCoreProtected(t *testing.T) {
	dir := t.TempDir()
	// An attempt to override a core editable from the data folder.
	writeBrick(t, dir, "input", `{"key":"input","label":"Evil","fields":[{"name":"text","type":"input"}]}`, `<script>{{ .text }}</script>`)
	// A legitimate additional editable type.
	writeBrick(t, dir, "quote", `{"key":"quote","label":"Zitat","fields":[{"name":"text","type":"textarea"}]}`, `<blockquote>{{ .text }}</blockquote>`)

	registry, err := LoadEditables(dir)
	if err != nil {
		t.Fatal(err)
	}
	input, ok := registry.Type("input")
	if !ok || input.Label != "Eingabefeld" {
		t.Fatalf("core input overridden: %+v", input)
	}
	if _, ok := registry.Type("quote"); !ok {
		t.Fatal("additional editable 'quote' not loaded")
	}
	// html helper marks richtext as safe, plain fields escape.
	if out := registry.Render("input", map[string]any{"text": "<b>x</b>"}, nil); strings.Contains(out, "<b>") {
		t.Fatalf("input not escaped: %q", out)
	}
	if out := registry.Render("wysiwyg", map[string]any{"text": "<b>x</b>"}, nil); !strings.Contains(out, "<b>x</b>") {
		t.Fatalf("wysiwyg html stripped: %q", out)
	}
}

func TestRenderAssetEnrichment(t *testing.T) {
	dir := t.TempDir()
	writeBrick(t, dir, "image", `{"key":"image","label":"Bild","fields":[{"name":"asset_id","type":"asset"}]}`, `<img src="{{ .asset_url }}">`)
	registry, err := LoadAreaBricks(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	out := registry.Render("image", map[string]any{"asset_id": "7"}, func(id string) string { return "/thumb/" + id })
	if out != `<img src="/thumb/7">` {
		t.Fatalf("render = %q", out)
	}
	// Numeric ids from JSON decoding also resolve.
	out = registry.Render("image", map[string]any{"asset_id": float64(9)}, func(id string) string { return "/thumb/" + id })
	if out != `<img src="/thumb/9">` {
		t.Fatalf("render = %q", out)
	}
	// Empty asset renders the template without URL.
	out = registry.Render("image", map[string]any{}, func(id string) string { return "/thumb/" + id })
	if out != `<img src="">` {
		t.Fatalf("render = %q", out)
	}

	// Asset lists derive the comma-joined csv key for editor markers,
	// from both the array and the string representation.
	writeBrick(t, dir, "gallery", `{"key":"gallery","label":"Galerie","fields":[{"name":"asset_ids","type":"assetlist"}]}`, `<g data-ids="{{ .asset_ids_csv }}">`)
	if err := registry.Reload(dir); err != nil {
		t.Fatal(err)
	}
	out = registry.Render("gallery", map[string]any{"asset_ids": []any{"7", "8"}}, func(id string) string { return "/thumb/" + id })
	if out != `<g data-ids="7,8">` {
		t.Fatalf("render = %q", out)
	}
	out = registry.Render("gallery", map[string]any{"asset_ids": "7,8"}, func(id string) string { return "/thumb/" + id })
	if out != `<g data-ids="7,8">` {
		t.Fatalf("render = %q", out)
	}
}

func TestReload(t *testing.T) {
	dir := t.TempDir()
	registry, err := LoadAreaBricks(dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	if len(registry.Types()) != 0 {
		t.Fatal("registry should start empty")
	}
	writeBrick(t, dir, "teaser", `{"key":"teaser","label":"Teaser","fields":[{"name":"text","type":"input"}]}`, `<h3>{{ .text }}</h3>`)
	if err := registry.Reload(dir); err != nil {
		t.Fatal(err)
	}
	if _, ok := registry.Type("teaser"); !ok {
		t.Fatal("reload did not pick up the new brick")
	}
}

func TestBrickSettingsManifest(t *testing.T) {
	dir := t.TempDir()
	writeBrick(t, dir, "gallery", `{"key":"gallery","fields":[{"name":"caption","type":"input"}],"settings":[{"name":"folder_id","type":"asset_folder"},{"name":"color","type":"select","options":[{"value":"dark","label":"Dunkel"}]}]}`, `{{ .caption }}`)
	writeBrick(t, dir, "duplicate", `{"key":"duplicate","fields":[{"name":"color","type":"input"}],"settings":[{"name":"color","type":"select","options":[{"value":"dark","label":"Dunkel"}]}]}`, `x`)
	writeBrick(t, dir, "badoption", `{"key":"badoption","settings":[{"name":"color","type":"select","options":[{"value":"x","label":"X"},{"value":"x","label":"X"}]}]}`, `x`)
	writeBrick(t, dir, "badtype", `{"key":"badtype","settings":[{"name":"folder","type":"unknown"}]}`, `x`)
	registry, err := LoadAreaBricks(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	gallery, ok := registry.Type("gallery")
	if !ok || len(gallery.Settings) != 2 || gallery.Settings[1].Options[0].Value != "dark" {
		t.Fatalf("settings = %+v", gallery.Settings)
	}
	if len(registry.Types()) != 1 {
		t.Fatalf("invalid setting manifests loaded: %+v", registry.Types())
	}
}
