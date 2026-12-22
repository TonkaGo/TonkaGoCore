package render

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func writeThemeFile(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// themeFixture builds a base theme plus a "shop" site override:
//
//	base: site/layout.html=LBASE, site/documents/default.html=BASE, site/documents/baseonly.html=BASEONLY
//	shop: site/documents/default.html=SHOP, site/documents/extra.html=EXTRA
func themeFixture(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	writeThemeFile(t, base, "site/layout.html", "LBASE")
	writeThemeFile(t, base, "site/documents/default.html", "BASE")
	writeThemeFile(t, base, "site/documents/baseonly.html", "BASEONLY")
	writeThemeFile(t, base, "sites/shop/site/documents/default.html", "SHOP")
	writeThemeFile(t, base, "sites/shop/site/documents/extra.html", "EXTRA")
	return base
}

func renderOne(t *testing.T, engine *TemplateEngine, name string) string {
	t.Helper()
	out, err := engine.Render(name, nil)
	if err != nil {
		t.Fatalf("render %s: %v", name, err)
	}
	return out
}

func TestThemeResolverDefaultAndSiteOverride(t *testing.T) {
	resolver := NewThemeResolver(nil, themeFixture(t))

	def, err := resolver.Default()
	if err != nil {
		t.Fatal(err)
	}
	if got := renderOne(t, def, "site/documents/default.html"); got != "BASE" {
		t.Fatalf("default page = %q, want BASE", got)
	}
	if _, err := def.Render("site/documents/extra.html", nil); !errors.Is(err, ErrTemplateMissing) {
		t.Fatalf("default extra err = %v, want ErrTemplateMissing", err)
	}

	shop, err := resolver.Engine("shop")
	if err != nil {
		t.Fatal(err)
	}
	if got := renderOne(t, shop, "site/documents/default.html"); got != "SHOP" {
		t.Fatalf("shop page = %q, want SHOP (site override wins)", got)
	}
	if got := renderOne(t, shop, "site/documents/extra.html"); got != "EXTRA" {
		t.Fatalf("shop extra = %q, want EXTRA (site-only template)", got)
	}
	if got := renderOne(t, shop, "site/documents/baseonly.html"); got != "BASEONLY" {
		t.Fatalf("shop baseonly = %q, want BASEONLY (fallback to base)", got)
	}
	if got := renderOne(t, shop, "site/layout.html"); got != "LBASE" {
		t.Fatalf("shop layout = %q, want LBASE (fallback to base)", got)
	}
}

func TestThemeResolverFallbacks(t *testing.T) {
	resolver := NewThemeResolver(nil, themeFixture(t))

	// Unknown site without a directory serves the default theme.
	other, err := resolver.Engine("other")
	if err != nil {
		t.Fatal(err)
	}
	if got := renderOne(t, other, "site/documents/default.html"); got != "BASE" {
		t.Fatalf("unknown site page = %q, want BASE", got)
	}

	// Invalid keys fall back to the default theme (no traversal).
	for _, key := range []string{"../evil", "a/b", "..", " shop "} {
		engine, err := resolver.Engine(key)
		if err != nil {
			t.Fatalf("key %q: %v", key, err)
		}
		got := renderOne(t, engine, "site/documents/default.html")
		want := "BASE"
		if key == " shop " {
			want = "SHOP" // trimmed to the valid shop key
		}
		if got != want {
			t.Fatalf("key %q page = %q, want %s", key, got, want)
		}
	}
}

func TestThemeResolverReload(t *testing.T) {
	base := themeFixture(t)
	resolver := NewThemeResolver(nil, base)

	def, err := resolver.Default()
	if err != nil {
		t.Fatal(err)
	}
	if got := renderOne(t, def, "site/documents/default.html"); got != "BASE" {
		t.Fatalf("before reload = %q, want BASE", got)
	}
	writeThemeFile(t, base, "site/documents/default.html", "CHANGED")
	if got := renderOne(t, def, "site/documents/default.html"); got != "BASE" {
		t.Fatalf("cached engine = %q, want BASE (no implicit reload)", got)
	}
	resolver.Reload()
	reloaded, err := resolver.Default()
	if err != nil {
		t.Fatal(err)
	}
	if got := renderOne(t, reloaded, "site/documents/default.html"); got != "CHANGED" {
		t.Fatalf("after reload = %q, want CHANGED", got)
	}
}

func TestThemeResolverFromEngine(t *testing.T) {
	base := themeFixture(t)
	engine, err := LoadTemplateEngine(nil, base)
	if err != nil {
		t.Fatal(err)
	}
	resolver := NewThemeResolverFromEngine(engine)
	for _, key := range []string{"", "shop", "anything"} {
		got, err := resolver.Engine(key)
		if err != nil {
			t.Fatal(err)
		}
		if got != engine {
			t.Fatalf("key %q: got different engine, want the single wrapped engine", key)
		}
	}
}

func TestBundleTemplatesLieBelowTheProject(t *testing.T) {
	base := t.TempDir()
	writeThemeFile(t, base, "site/b.html", "project")
	writeThemeFile(t, base, "sites/alpine/site/c.html", "site")
	resolver := NewThemeResolver([]fs.FS{fstest.MapFS{
		"site/a.html": {Data: []byte("bundle")}, "site/b.html": {Data: []byte("bundle")}, "site/c.html": {Data: []byte("bundle")},
	}}, base)
	for key, want := range map[string]string{"": "bundle project bundle", "alpine": "bundle project site"} {
		engine, err := resolver.Engine(key)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, name := range []string{"site/a.html", "site/b.html", "site/c.html"} {
			text, err := engine.Render(name, nil)
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, text)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("site %q: %v, want %s", key, got, want)
		}
	}
}
