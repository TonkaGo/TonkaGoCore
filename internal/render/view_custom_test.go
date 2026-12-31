package render

// Custom editable placement and the brick asset URL collection
// (ARCHITECTURE.md §Erweiterbarkeit).

import (
	"context"
	"github.com/TonkaGo/TonkaGoCore/site"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	editablesLoader "github.com/TonkaGo/TonkaGoCore/internal/editables"
)

// testViewWithCustomEditable builds a view whose editable registry
// carries one disk-loaded custom type ("gallery") besides the core set.
func testViewWithCustomEditable(t *testing.T, editables []core.DocumentEditable, editmode bool) *DocumentView {
	t.Helper()
	dir := t.TempDir()
	folder := filepath.Join(dir, "gallery")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "brick.json"),
		[]byte(`{"key":"gallery","label":"Galerie","fields":[{"name":"ids","type":"input"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "render.html"),
		[]byte(`<div class="gallery">{{ .ids }}</div>`), 0o644); err != nil {
		t.Fatal(err)
	}
	bricksReg, err := editablesLoader.LoadAreaBricks(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	types, err := editablesLoader.LoadEditables(dir)
	if err != nil {
		t.Fatal(err)
	}
	return NewDocumentView(context.Background(), editables, bricksReg, types, func(assetID, thumbnail string) string {
		return "/assets/" + assetID
	}, editmode, nil)
}

// testViewWithBrick builds a view over a brick dir the test controls
// (one css/scripts-declaring brick) plus the given editables.
func testViewWithBrick(t *testing.T, editables []core.DocumentEditable, editmode bool) *DocumentView {
	t.Helper()
	dir := t.TempDir()
	folder := filepath.Join(dir, "banner")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "brick.json"),
		[]byte(`{"key":"banner","label":"Banner","css":["banner.css"],"scripts":["banner.js"],"fields":[{"name":"text","type":"input"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "render.html"),
		[]byte(`<div class="banner">{{ .text }}</div>`), 0o644); err != nil {
		t.Fatal(err)
	}
	bricksReg, err := editablesLoader.LoadAreaBricks(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	types, err := editablesLoader.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	return NewDocumentView(context.Background(), editables, bricksReg, types, func(assetID, thumbnail string) string {
		return "/assets/" + assetID
	}, editmode, nil)
}

func TestCustomEditablePlacement(t *testing.T) {
	// Unknown types render nothing public and a marker in editmode.
	view := testView(t, nil, false)
	if got := string(view.custom("missing", "x")); got != "" {
		t.Fatalf("unknown custom public = %q, want empty", got)
	}

	edit := testView(t, nil, true)
	marker := string(edit.custom("missing", "x"))
	if !strings.Contains(marker, `data-tonkago-editable="x"`) || !strings.Contains(marker, `data-tonkago-type="missing"`) {
		t.Fatalf("unknown custom editmode = %q", marker)
	}

	// A disk-loaded custom editable type renders through the registry.
	stored := testViewWithCustomEditable(t, editableRows(
		row("picks", "gallery", map[string]any{"ids": "7,9"}),
	), false)
	out := stored.custom("gallery", "picks")
	if !strings.Contains(string(out), `class="gallery"`) || !strings.Contains(string(out), "7,9") {
		t.Fatalf("custom render = %q", out)
	}
}

func TestBrickAssetURLCollection(t *testing.T) {
	view := testViewWithBrick(t, editableRows(
		row("areas:content", "block", map[string]any{"bricks": []any{
			map[string]any{"id": "b1", "type": "banner", "data": map[string]any{"text": "Hallo"}},
			map[string]any{"id": "b2", "type": "banner", "data": map[string]any{"text": "Nochmal"}},
		}}),
	), false)
	if _, err := view.area("content"); err != nil {
		t.Fatal(err)
	}
	css := view.BrickCSS()
	if len(css) != 1 || css[0] != "/brick-assets/banner/banner.css" {
		t.Fatalf("css %v", css)
	}
	scripts := view.BrickScripts()
	if len(scripts) != 1 || scripts[0] != "/brick-assets/banner/banner.js" {
		t.Fatalf("scripts %v", scripts)
	}
	// Unused: empty lists, no nil slices for the template.
	empty := testViewWithBrick(t, nil, false)
	if len(empty.BrickCSS()) != 0 || len(empty.BrickScripts()) != 0 {
		t.Fatal("unused view reports assets")
	}

	// LayoutStyles: brick styles first, then the site build; per-layout
	// options drop them for all or for listed bricks.
	view.SetLayoutAssets(func(string) ([]string, string) { return []string{"/static/main.css"}, "" })
	brickLink := `<link rel="stylesheet" href="/brick-assets/banner/banner.css">`
	siteLink := `<link rel="stylesheet" href="/static/main.css">`
	for _, tc := range []struct {
		options []string
		want    string
	}{
		{nil, brickLink + siteLink},
		{[]string{"no-brick-css"}, siteLink},
		{[]string{"no-brick-css:slider, banner"}, siteLink},
		{[]string{"no-brick-css:slider"}, brickLink + siteLink},
	} {
		if got := string(view.LayoutStyles("main", tc.options...)); got != tc.want {
			t.Fatalf("LayoutStyles(%v) = %q", tc.options, got)
		}
	}
}

func TestWrapBrickCSS(t *testing.T) {
	if got := string(WrapBrickCSS([]byte(".a{color:red}"))); got != "@layer tonkago-bricks {\n.a{color:red}\n}\n" {
		t.Fatalf("wrapped = %q", got)
	}
	for _, raw := range []string{`@import url("x.css");`, `@charset "utf-8"; .a{}`, `@LAYER base { .a{} }`} {
		if got := string(WrapBrickCSS([]byte(raw))); got != raw {
			t.Fatalf("%q must stay unwrapped, got %q", raw, got)
		}
	}
}

func TestBrickTreeContext(t *testing.T) {
	v := testViewWithBrick(t, nil, false)
	v.Tree.Documents = site.NewTree(func(id int64, _ string) *site.TreeNode { return &site.TreeNode{ID: id} }, nil, nil)
	v.SetLanguageSupport(LanguageSupport{Language: "de"})
	called := false
	v.bricks.SetActions(map[string]editablesLoader.BrickAction{"banner": func(ctx context.Context, _ string, _ map[string]any, _ bool, _ func(string, ...any) (string, error)) (map[string]any, error) {
		called = BrickTrees(ctx).Documents.ByID(42) != nil && BrickLanguage(ctx) == "de"
		return nil, nil
	}})
	if _, err := v.brick("banner", map[string]any{"text": "Example"}); err != nil || !called {
		t.Fatal(err, called)
	}
}
