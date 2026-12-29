package form

import (
	"net/url"
	"strings"
	"testing"
)

func TestTranslationDomain(t *testing.T) {
	texts := map[string]string{
		"forms/Firma": "Company", "forms/Name": "Name", "forms/form.required": "Missing!",
		"messages/Firma": "Business", "messages/Name": "Surname", "messages/Senden": "Send it",
	}
	locale := Locale{
		Language:    "en",
		Translate:   func(key string) string { return texts["messages/"+key] },
		TranslateIn: func(domain, key string) string { return texts[domain+"/"+key] },
	}
	build := func() *Definition {
		return New("contact").Text("company", Label("Firma"), Required()).Text("name", Label("Name")).SubmitLabel("Senden")
	}
	own := build().TranslationDomain("forms")
	html := string(own.Render(RenderState{Locale: locale}))
	// The own domain wins, an untranslated entry leaves the site translation.
	for _, text := range []string{"Company", "Surname", "Send it"} {
		if !strings.Contains(html, text) {
			t.Errorf("%q is missing in %s", text, html)
		}
	}
	if got := own.Validate(Input{Values: url.Values{}, Locale: locale}).Errors["company"]; got != "Missing!" {
		t.Errorf("message = %q", got)
	}
	if html := string(build().Render(RenderState{Locale: locale})); !strings.Contains(html, "Business") {
		t.Errorf("a form without a domain uses the site: %s", html)
	}
}
