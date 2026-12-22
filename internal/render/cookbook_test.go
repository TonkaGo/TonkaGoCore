package render

import (
	"bytes"
	"html/template"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestTemplateCookbook(t *testing.T) {
	data, err := os.ReadFile("../../docs/template-cookbook.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := regexp.MustCompile("(?s)```html\\n(.*?)```").FindAllSubmatch(data, -1)
	if len(blocks) != 4 {
		t.Fatal("expected four examples")
	}
	for i, block := range blocks {
		tmpl, err := template.New("example").Funcs(TemplateFuncs()).Parse(string(block[1]))
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			for _, editing := range []bool{true, false} {
				var b bytes.Buffer
				if err := tmpl.Execute(&b, map[string]any{"Doc": testView(t, nil, editing)}); err != nil {
					t.Fatal(err)
				}
				if strings.Contains(b.String(), "/static/editables.css") != editing {
					t.Fatalf("unexpected stylesheet in edit mode %t: %s", editing, b.String())
				}
			}
		}
		if i == 1 {
			var b bytes.Buffer
			if err := tmpl.Execute(&b, nil); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(b.String(), "Item 2.") || !strings.Contains(b.String(), "Special offers") {
				t.Fatal(b.String())
			}
		}
	}
	ref, err := os.ReadFile("../../docs/template-helpers.md")
	if err != nil {
		t.Fatal(err)
	}
	for name := range TemplateFuncs() {
		if !strings.Contains(string(ref), "`"+name+"`") && !strings.Contains(string(ref), "`"+name+" ") {
			t.Errorf("missing helper %s", name)
		}
	}
}
