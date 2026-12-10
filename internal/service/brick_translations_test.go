package service

import (
	"reflect"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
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
	got := LocalizeBricks(bricks, rows)[0]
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
	got, err := brickTranslationTexts(brick)
	if err != nil {
		t.Fatal(err)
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
