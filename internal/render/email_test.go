package render

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestCompiledInky(t *testing.T) {
	const name = "site/emails/dispatch.inky.html"
	const mso = "<!--[if mso]><v:roundrect></v:roundrect><![endif]-->"
	const source = mso + "<!--[if !mso]><!--><center>{{ . }}</center><!--<![endif]-->"
	engine, err := LoadTemplateEngine(fstest.MapFS{
		name:                      {Data: []byte(source)},
		"site/emails/plain.html":  {Data: []byte("<p>{{ . }}</p>")},
		"site/emails/legacy.html": {Data: []byte("<container>Hi</container>")},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	got, err := engine.RenderEmail(name, "<script>")
	if err != nil || got != strings.Replace(source, "{{ . }}", "&lt;script&gt;", 1) {
		t.Fatalf("%s %v", got, err)
	}
	if got, err = engine.RenderEmail("site/emails/plain.html", "Hi"); err != nil || got != "<p>Hi</p>" {
		t.Fatal(got, err)
	}
	if got, err = engine.RenderEmail("site/emails/legacy.html", nil); err != nil || !strings.Contains(got, "<table") {
		t.Fatal(got, err)
	}
	if _, err = LoadTemplateEngine(fstest.MapFS{name: {Data: []byte("<!--[if mso]>{{ . }}<![endif]-->")}}, ""); err == nil {
		t.Fatal("dynamic MSO block accepted")
	}
}
