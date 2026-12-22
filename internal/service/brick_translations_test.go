package service

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestLocalizeBricksPreservesRegistryAndOptionValues(t *testing.T) {
	bricks := []core.BrickType{{
		Key: "gallery", Label: "Gallery", Description: "Description",
		Fields: []core.BrickField{{Name: "images", Label: "Images"}},
		Settings: []core.BrickField{{Name: "color", Label: "Background", Options: []core.BrickOption{
			{Value: "a.b", Label: "Light"}, {Value: "dark", Label: "Dark"},
		}}},
	}}
	rows := []core.Translation{
		{Domain: "studio", Key: "brick.gallery.label", Text: "Galerie"},
		{Domain: "studio", Key: "brick.gallery.fields.images.label", Text: "Bilder"},
		{Domain: "studio", Key: "brick.gallery.settings.color.options.a%2Eb.label", Text: "Hell"},
	}
	got := LocalizeBricks(bricks, rows, "de")[0]
	if got.Label != "Galerie" || got.Description != "Description" || got.Fields[0].Label != "Bilder" ||
		got.Settings[0].Options[0].Label != "Hell" || got.Settings[0].Options[0].Value != "a.b" {
		t.Fatalf("localized brick = %+v", got)
	}
	if bricks[0].Label != "Gallery" || bricks[0].Fields[0].Label != "Images" || bricks[0].Settings[0].Options[0].Label != "Light" {
		t.Fatalf("registry modified: %+v", bricks[0])
	}
}

func TestBrickTranslationKeysEscapeSeparators(t *testing.T) {
	brick := core.BrickType{Key: "gallery", Settings: []core.BrickField{{
		Name: "color", Label: "Color", Options: []core.BrickOption{{Value: "a.b", Label: "One"}, {Value: "a%2Eb", Label: "Two"}},
	}}}
	texts, err := brickTranslationTexts(brick)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, entry := range texts {
		got[entry.key] = entry.text
	}
	want := map[string]string{
		"brick.gallery.settings.color.label":                 "Color",
		"brick.gallery.settings.color.options.a%2Eb.label":   "One",
		"brick.gallery.settings.color.options.a%252Eb.label": "Two",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("keys = %#v", got)
	}
}

func TestBrickTranslationRowsIncludeManifestLanguages(t *testing.T) {
	bricks := []core.BrickType{{
		Key: "headline", Label: "Headline",
		Fields: []core.BrickField{{Name: "text", Label: "Text"}},
		Translations: map[string]map[string]string{
			"de_CH": {"label": "Überschrift"},
			"fr":    {"label": "Titre", "fields.text.label": "Texte"},
			"en":    {"label": "ignored, English is the manifest text"},
		},
	}}
	rows, err := BrickTranslationRows(bricks)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, row := range rows {
		if row.Domain != "studio" {
			t.Fatalf("domain %q", row.Domain)
		}
		got[row.Language+" "+row.Key] = row.Text
	}
	want := map[string]string{
		"en brick.headline.label":             "Headline",
		"en brick.headline.fields.text.label": "Text",
		"de-ch brick.headline.label":          "Überschrift",
		"fr brick.headline.label":             "Titre",
		"fr brick.headline.fields.text.label": "Texte",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rows = %#v", got)
	}
}

func TestLocalizeBricksManifestTranslations(t *testing.T) {
	bricks := []core.BrickType{{
		Key: "headline", Label: "Headline", Description: "Section heading",
		Fields: []core.BrickField{{Name: "text", Label: "Text"}},
		Translations: map[string]map[string]string{
			"de": {"label": "Überschrift", "fields.text.label": "Titel"},
		},
	}}
	got := LocalizeBricks(bricks, nil, "de-CH")[0]
	if got.Label != "Überschrift" || got.Fields[0].Label != "Titel" || got.Description != "Section heading" {
		t.Fatalf("manifest translation not used: %+v", got)
	}
	edited := []core.Translation{{Domain: "studio", Key: "brick.headline.label", Text: "Zwischentitel"}}
	if got := LocalizeBricks(bricks, edited, "de")[0]; got.Label != "Zwischentitel" {
		t.Fatalf("edited row must win: %q", got.Label)
	}
	if got := LocalizeBricks(bricks, nil, "fr")[0]; got.Label != "Headline" {
		t.Fatalf("base text expected: %q", got.Label)
	}
}

// A brick without fields must reach the studio as [] (it maps over the
// list; null crashed the page builder with "reading 'map'").
func TestLocalizeBricksSendsEmptyFieldsList(t *testing.T) {
	out := LocalizeBricks([]core.BrickType{{Key: "gallery", Label: "Gallery"}}, nil, "de")
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"fields":[]`) {
		t.Fatalf("fields not an empty list: %s", raw)
	}
}
