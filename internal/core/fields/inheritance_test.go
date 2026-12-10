package fields

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestResolveInheritedData(t *testing.T) {
	definition := ClassDefinition{Fields: []FieldDefinition{
		{Name: "title", Localized: true},
		{Name: "size"},
		{Name: "enabled"},
		{Name: "amount"},
		{Name: "description"},
	}}
	parent := map[string]any{
		"title":       map[string]any{"de": "Mantel", "en": "Coat"},
		"size":        "M",
		"enabled":     true,
		"amount":      9,
		"description": "Beschreibung",
	}
	child := map[string]any{
		"title":       map[string]any{"de": ""},
		"enabled":     false,
		"amount":      0,
		"description": nil,
	}
	got, err := ResolveInheritedData(definition, parent, child)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"title":       map[string]any{"de": "", "en": "Coat"},
		"size":        "M",
		"enabled":     false,
		"amount":      0,
		"description": nil,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	if parent["title"].(map[string]any)["de"] != "Mantel" || len(child["title"].(map[string]any)) != 1 {
		t.Fatal("input maps were modified")
	}

	parent["size"] = "L"
	delete(child, "enabled")
	got, err = ResolveInheritedData(definition, parent, child)
	if err != nil {
		t.Fatal(err)
	}
	if got["size"] != "L" || got["enabled"] != true {
		t.Fatalf("updated and restored inheritance: %#v", got)
	}
}

func TestResolveInheritedDataRejectsInvalidLocalizedValues(t *testing.T) {
	definition := ClassDefinition{Fields: []FieldDefinition{{Name: "title", Localized: true}}}
	for _, tc := range []struct {
		name      string
		parent    map[string]any
		overrides map[string]any
	}{
		{"child", nil, map[string]any{"title": "not localized"}},
		{"parent", map[string]any{"title": "not localized"}, map[string]any{"title": map[string]any{"de": "Text"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ResolveInheritedData(definition, tc.parent, tc.overrides); err == nil {
				t.Fatal("expected invalid localized value to fail")
			}
		})
	}
}

func TestResolveInheritedDataAcrossGenerations(t *testing.T) {
	definition := ClassDefinition{Fields: []FieldDefinition{
		{Name: "title", Localized: true},
		{Name: "size"},
	}}
	grandparent := map[string]any{
		"title": map[string]any{"de": "Mantel", "en": "Coat"},
		"size":  "M",
	}
	parent, err := ResolveInheritedData(definition, grandparent, map[string]any{
		"title": map[string]any{"en": "Jacket"},
	})
	if err != nil {
		t.Fatal(err)
	}
	child, err := ResolveInheritedData(definition, parent, map[string]any{"size": "L"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"title": map[string]any{"de": "Mantel", "en": "Jacket"},
		"size":  "L",
	}
	if !reflect.DeepEqual(child, want) {
		t.Fatalf("got %#v, want %#v", child, want)
	}
}

func TestValidateInheritedObjectData(t *testing.T) {
	definition, err := ParseClassDefinition(jsonValue(t, `{"fields":[
			{"name":"title","type":"input","required":true,"localized":true},
			{"name":"size","type":"input","required":true},
			{"name":"image","type":"asset"},
			{"name":"note","type":"input"},
			{"name":"caption","type":"input","localized":true},
			{"name":"enabled","type":"checkbox"}
		]}`))
	if err != nil {
		t.Fatal(err)
	}
	parent := jsonValue(t, `{"title":{"de":"Mantel","en":"Coat"},"size":"M","image":1,"note":"parent","caption":{"de":"Bild","en":"Image"},"enabled":true}`).(map[string]any)
	overrides := jsonValue(t, `{"image":2,"note":null,"caption":{"de":null,"en":""},"enabled":false}`).(map[string]any)
	effective, own, err := ValidateInheritedObjectData(definition, parent, overrides, []string{"de", "en"})
	if err != nil {
		t.Fatal(err)
	}
	wantEffective := map[string]any{
		"title": map[string]any{"de": "Mantel", "en": "Coat"},
		"size":  "M", "image": int64(2), "caption": map[string]any{"en": ""}, "enabled": false,
	}
	wantOwn := map[string]any{
		"image": int64(2), "note": nil, "caption": map[string]any{"de": nil, "en": ""}, "enabled": false,
	}
	if !reflect.DeepEqual(effective, wantEffective) || !reflect.DeepEqual(own, wantOwn) {
		t.Fatalf("effective = %#v, overrides = %#v", effective, own)
	}
	if overrides["image"] != json.Number("2") || parent["note"] != "parent" {
		t.Fatal("input maps were modified")
	}
	resolved, err := ResolveInheritedData(definition, parent, own)
	if err != nil || resolved["note"] != nil || resolved["caption"].(map[string]any)["de"] != nil {
		t.Fatalf("normalized overrides did not preserve explicit clears: %#v, %v", resolved, err)
	}
}

func TestValidateInheritedObjectDataRejectsInvalidEffectiveValues(t *testing.T) {
	definition, err := ParseClassDefinition(jsonValue(t, `{"fields":[
			{"name":"size","type":"input","required":true},
			{"name":"title","type":"input","localized":true}
		]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		parent    string
		overrides string
	}{
		{"required cleared", `{"size":"M"}`, `{"size":null}`},
		{"required missing", `{}`, `{}`},
		{"invalid inherited value", `{"size":42}`, `{}`},
		{"unknown override", `{"size":"M"}`, `{"unknown":null}`},
		{"invalid language", `{"size":"M"}`, `{"title":{"fr":"Texte"}}`},
		{"invalid localized override", `{"size":"M"}`, `{"title":"Text"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parent := jsonValue(t, tc.parent).(map[string]any)
			overrides := jsonValue(t, tc.overrides).(map[string]any)
			if _, _, err := ValidateInheritedObjectData(definition, parent, overrides, []string{"de", "en"}); err == nil {
				t.Fatal("expected invalid inherited data to fail")
			}
		})
	}
}
