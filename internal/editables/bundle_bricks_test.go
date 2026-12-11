package editables

import (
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

	registry, err := LoadAreaBricks(dir, bundleFS)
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
	registry, err := LoadAreaBricks(t.TempDir(), bundleFS)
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
	registry, err := LoadAreaBricks(dir, bundleFS)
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
