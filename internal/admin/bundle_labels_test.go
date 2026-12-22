package admin

import (
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"testing"
)

func TestRequestScopedBundleLabels(t *testing.T) {
	p := PluginRegistration{Key: "example", Translate: func(lang, key string) string { return "fallback" }}
	local := p.localized(func() render.LanguageSupport {
		return render.LanguageSupport{Language: "fr", DomainTexts: map[string]map[string]map[string]string{"studio": {"fr": {"bundle.example.Title": "Titre", "bundle.other.Title": "Nom"}}}}
	})
	if local.label("fr", "Title") != "Titre" || local.label("fr", "Other") != "fallback" {
		t.Fatal("wrong studio translation")
	}
	if p.label("en", "Title") != "fallback" {
		t.Fatal("translation escaped request")
	}
}
