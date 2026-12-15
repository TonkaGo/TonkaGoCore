package render

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestEngineCustomTemplateFuncsOverrideBuiltins(t *testing.T) {
	engine, err := LoadTemplateEngine(fstest.MapFS{
		"page.html": {Data: []byte(`{{ "abc" | shout }} {{ "ABC" | lower }} {{ dict "a" 1 | len }}`)},
	}, "", WithFuncs(map[string]any{
		"shout": func(s string) string { return strings.ToUpper(s) + "!" },
	}))
	if err != nil {
		t.Fatal(err)
	}
	out, err := engine.Render("page.html", nil)
	if err != nil {
		t.Fatal(err)
	}
	if out != "ABC! abc 1" {
		t.Fatalf("rendered = %q, want %q", out, "ABC! abc 1")
	}
}
