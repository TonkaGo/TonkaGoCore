package render

import "testing"

func TestPageLayoutExtends(t *testing.T) {
	engine := &TemplateEngine{sources: map[string]string{
		"site/layout.html":              `{{ block "content" . }}{{ end }}`,
		"site/layouts/landing.html":     `<main class="landing">{{ block "content" . }}{{ end }}</main>`,
		"site/documents/landing.html":   `{{ define "extends" }}site/layouts/landing.html{{ end }}{{ define "content" }}hi{{ end }}`,
		"site/documents/plain.html":     `{{ define "content" }}plain{{ end }}`,
		"site/documents/missing.html":   `{{- define "extends" -}} site/layouts/none.html {{- end -}}`,
		"site/documents/traversal.html": `{{ define "extends" }}../secret.html{{ end }}`,
	}}
	if got := engine.PageLayout("site/documents/landing.html"); got != "site/layouts/landing.html" {
		t.Fatalf("landing layout = %q", got)
	}
	for _, page := range []string{"site/documents/plain.html", "site/documents/missing.html", "site/documents/traversal.html", "site/documents/unknown.html"} {
		if got := engine.PageLayout(page); got != "" {
			t.Fatalf("%s: unexpected layout %q", page, got)
		}
	}
	html, err := engine.RenderLayout(engine.PageLayout("site/documents/landing.html"), "site/documents/landing.html", nil)
	if err != nil || html != `<main class="landing">hi</main>` {
		t.Fatalf("render = %q, %v", html, err)
	}
}
