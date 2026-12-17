package render

import (
	"encoding/json"
	"testing"
)

func TestLocalizedTextAcceptsStringAndMap(t *testing.T) {
	var plain, byLanguage localizedText
	if err := json.Unmarshal([]byte(`"Alpen"`), &plain); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"de":"Alpen","en":"Alps"}`), &byLanguage); err != nil {
		t.Fatal(err)
	}
	if got := plain.resolve([]string{"en", "de"}, true); got != "Alpen" {
		t.Fatalf("legacy string must apply to every language, got %q", got)
	}
	if got := byLanguage.resolve([]string{"en", "de"}, true); got != "Alps" {
		t.Fatalf("document language first, got %q", got)
	}
	if got := byLanguage.resolve([]string{"fr", "de"}, true); got != "Alpen" {
		t.Fatalf("fallback chain, got %q", got)
	}
	if got := byLanguage.resolve([]string{"fr"}, true); got != "" {
		t.Fatalf("no value in chain and no neutral value, got %q", got)
	}
	mixed := localizedText{"": "Berge", "en": " "}
	if got := mixed.resolve([]string{"en"}, true); got != "Berge" {
		t.Fatalf("blank language value falls back to neutral, got %q", got)
	}
	if got := byLanguage.resolve(nil, false); got != "Alpen" {
		t.Fatalf("without language support the first filled code wins, got %q", got)
	}
}

func TestAssetTextsDecodeAllFields(t *testing.T) {
	var metadata struct {
		Alt            localizedText `json:"alt"`
		Title          localizedText `json:"title"`
		SEODescription localizedText `json:"seo_description"`
		Copyright      string        `json:"copyright"`
	}
	raw := `{"alt":{"de":"a"},"title":"T","seo_description":{"en":"D"},"copyright":"© X","focus_x":10}`
	if err := json.Unmarshal([]byte(raw), &metadata); err != nil {
		t.Fatal(err)
	}
	if metadata.Title.resolve([]string{"de"}, true) != "T" || metadata.SEODescription.resolve([]string{"en"}, true) != "D" || metadata.Copyright != "© X" {
		t.Fatalf("unexpected decode: %+v", metadata)
	}
}
