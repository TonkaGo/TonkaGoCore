package editables

import (
	"html/template"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

// Bundle bricks load from the FS; a disk folder with the same key
// overrides the bundle brick (project override wins).
func TestLoadAreaBricksBundleThenDiskOverride(t *testing.T) {
	bundleFS := fstest.MapFS{
		"banner/brick.json":  &fstest.MapFile{Data: []byte(`{"key":"banner","label":"Bundle banner","css":["banner.css"],"fields":[{"name":"text","type":"input"}]}`)},
		"banner/render.html": &fstest.MapFile{Data: []byte(`<div>bundle {{ .text }}</div>`)},
		"banner/banner.css":  &fstest.MapFile{Data: []byte(".bundle{color:red}")},
		"card/brick.json":    &fstest.MapFile{Data: []byte(`{"key":"card","label":"Card","fields":[{"name":"title","type":"input"}]}`)},
		"card/render.html":   &fstest.MapFile{Data: []byte(`<div>bundle card</div>`)},
	}
	dir := t.TempDir()
	folder := filepath.Join(dir, "banner")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "brick.json"),
		[]byte(`{"key":"banner","label":"Disk banner","fields":[{"name":"text","type":"input"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "render.html"), []byte(`<div>disk {{ .text }}</div>`), 0o644); err != nil {
		t.Fatal(err)
	}

	registry, err := LoadAreaBricks(dir, nil, bundleFS)
	if err != nil {
		t.Fatal(err)
	}
	banner, ok := registry.Type("banner")
	if !ok || banner.Label != "Disk banner" {
		t.Fatalf("disk override lost: %+v ok=%v", banner, ok)
	}
	if _, ok := registry.Type("card"); !ok {
		t.Fatal("bundle-only brick card missing")
	}
	got := registry.Render("banner", map[string]any{"text": "hi"}, nil)
	if got != "<div>disk hi</div>" {
		t.Fatalf("disk render = %q", got)
	}
	got = registry.Render("card", nil, nil)
	if got != "<div>bundle card</div>" {
		t.Fatalf("bundle render = %q", got)
	}
}

// A bundle brick's declared css resolves from the bundle FS when no
// disk folder exists; undeclared files and unknown types refuse.
func TestBrickAssetFallsBackToBundleSource(t *testing.T) {
	bundleFS := fstest.MapFS{
		"banner/brick.json":  &fstest.MapFile{Data: []byte(`{"key":"banner","label":"Banner","css":["banner.css"],"fields":[{"name":"text","type":"input"}]}`)},
		"banner/render.html": &fstest.MapFile{Data: []byte(`<div>x</div>`)},
		"banner/banner.css":  &fstest.MapFile{Data: []byte(".banner{color:red}")},
		"banner/secret.txt":  &fstest.MapFile{Data: []byte("no")},
	}
	registry, err := LoadAreaBricks(t.TempDir(), nil, bundleFS)
	if err != nil {
		t.Fatal(err)
	}
	content, ok := registry.BrickAsset("banner", "banner.css")
	if !ok || string(content) != ".banner{color:red}" {
		t.Fatalf("bundle asset = %q ok=%v", content, ok)
	}
	if _, ok := registry.BrickAsset("banner", "secret.txt"); ok {
		t.Fatal("undeclared file served")
	}
	if _, ok := registry.BrickAsset("unknown", "banner.css"); ok {
		t.Fatal("unknown brick served")
	}
}

// Reload keeps bundle bricks and re-applies disk overrides.
func TestReloadKeepsBundleBricksAndOverrides(t *testing.T) {
	bundleFS := fstest.MapFS{
		"card/brick.json":  &fstest.MapFile{Data: []byte(`{"key":"card","label":"Bundle card","fields":[{"name":"title","type":"input"}]}`)},
		"card/render.html": &fstest.MapFile{Data: []byte(`<div>bundle</div>`)},
	}
	dir := t.TempDir()
	registry, err := LoadAreaBricks(dir, nil, bundleFS)
	if err != nil {
		t.Fatal(err)
	}
	if got := registry.Render("card", nil, nil); got != "<div>bundle</div>" {
		t.Fatalf("before reload = %q", got)
	}
	folder := filepath.Join(dir, "card")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "brick.json"),
		[]byte(`{"key":"card","label":"Disk card","fields":[{"name":"title","type":"input"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "render.html"), []byte(`<div>disk</div>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := registry.Reload(dir); err != nil {
		t.Fatal(err)
	}
	if got := registry.Render("card", nil, nil); got != "<div>disk</div>" {
		t.Fatalf("after reload = %q", got)
	}
}

// A project folder replaces only the files it contains.
func TestProjectOverridesSingleFiles(t *testing.T) {
	bundleFS := fstest.MapFS{
		"card/brick.json":  &fstest.MapFile{Data: []byte(`{"key":"card","label":"Card","css":["card.css"],"fields":[{"name":"title","type":"input"}]}`)},
		"card/render.html": &fstest.MapFile{Data: []byte(`<div>bundle {{ .title | shout }}</div>`)},
		"card/card.css":    &fstest.MapFile{Data: []byte(".card{}")},
	}
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, "card"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "card", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	funcs := template.FuncMap{
		"shout": func(s string) string { return s + "!" },
		"html":  func(string) string { return "a project cannot change html" },
	}
	registry, err := LoadAreaBricks(dir, funcs, bundleFS)
	if err != nil {
		t.Fatal(err)
	}
	check := func(html string, project bool) {
		t.Helper()
		if err := registry.Reload(dir); err != nil {
			t.Fatal(err)
		}
		if got := registry.Render("card", map[string]any{"title": "hi"}, nil); got != html {
			t.Errorf("render = %q, want %q", got, html)
		}
		if registry.FromProject("card") != project {
			t.Errorf("FromProject = %v", !project)
		}
		if css, ok := registry.BrickAsset("card", "card.css"); !ok || string(css) != ".card{}" {
			t.Errorf("css = %q, %v", css, ok)
		}
	}
	check("<div>bundle hi!</div>", false)
	write("render.html", `<p>{{ html "<b>" }}{{ .title | shout }}</p>`)
	check("<p><b>hi!</p>", true)
	// An unknown function leaves the brick of the bundle in place.
	write("render.html", `{{ .title | missing }}`)
	check("<div>bundle hi!</div>", false)
	if err := os.Remove(filepath.Join(dir, "card/render.html")); err != nil {
		t.Fatal(err)
	}
	write("brick.json", `{"key":"card","label":"Mine","css":["card.css"],"fields":[{"name":"title","type":"input"}]}`)
	check("<div>bundle hi!</div>", true)
	if card, _ := registry.Type("card"); card.Label != "Mine" {
		t.Errorf("label = %q", card.Label)
	}
}
