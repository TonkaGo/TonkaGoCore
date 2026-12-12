package fields

import (
	"encoding/json"
	"testing"
)

func TestValidatePasswordField(t *testing.T) {
	if v, code := validatePasswordField(nil, "secret"); code != "" || v != "secret" {
		t.Fatalf("password = %v, %q", v, code)
	}
	if _, code := validatePasswordField(nil, 42); code != "type" {
		t.Fatalf("code = %q, want type", code)
	}
}

func TestValidateSliderField(t *testing.T) {
	field := &FieldDefinition{Options: []string{"0", "100", "5"}}
	if v, code := validateSliderField(field, "42"); code != "" || v != 42.0 {
		t.Fatalf("slider = %v, %q", v, code)
	}
	if _, code := validateSliderField(field, 150); code != "option" {
		t.Fatalf("code = %q, want option", code)
	}
	if _, code := validateSliderField(field, "x"); code != "type" {
		t.Fatalf("code = %q, want type", code)
	}
	// Defaults without options: 0..100.
	if _, code := validateSliderField(&FieldDefinition{}, 50); code != "" {
		t.Fatalf("default range code = %q", code)
	}
	if _, code := validateSliderField(field, json.Number("7")); code != "" {
		t.Fatalf("json.Number code = %q", code)
	}
}

func TestValidateColorField(t *testing.T) {
	if v, code := validateColorField(nil, "rgba(184, 104, 40, 1)"); code != "" || v != "rgba(184, 104, 40, 1)" {
		t.Fatalf("color = %v, %q", v, code)
	}
	for _, bad := range []any{"red", "rgb(1,2,3)", "#b86828", 12} {
		if _, code := validateColorField(nil, bad); code == "" {
			t.Fatalf("color %v must be refused", bad)
		}
	}
}

func TestValidateURLSlugField(t *testing.T) {
	if v, code := validateURLSlugField(nil, "hello-world-2"); code != "" || v != "hello-world-2" {
		t.Fatalf("slug = %v, %q", v, code)
	}
	for _, bad := range []any{"Hello", "-lead", "trail-", "a--b", "a b", ""} {
		if _, code := validateURLSlugField(nil, bad); code == "" {
			t.Fatalf("slug %q must be refused", bad)
		}
	}
}

func TestValidateLanguageFields(t *testing.T) {
	if v, code := validateLanguageField(nil, "DE_CH"); code != "" || v != "de_ch" {
		t.Fatalf("language = %v, %q", v, code)
	}
	if _, code := validateLanguageField(nil, "x"); code != "type" {
		t.Fatalf("code = %q, want type", code)
	}
	v, code := validateLanguagesField(nil, []any{"de", "DE", "fr"})
	if code != "" {
		t.Fatalf("languages code = %q", code)
	}
	list := v.([]any)
	if len(list) != 2 || list[0] != "de" || list[1] != "fr" {
		t.Fatalf("languages = %v, want deduped [de fr]", list)
	}
}

func TestValidateDateRangeField(t *testing.T) {
	value := map[string]any{"from": "2026-01-01", "to": "2026-01-31"}
	if v, code := validateDateRangeField(nil, value); code != "" {
		t.Fatalf("range = %v, %q", v, code)
	}
	reversed := map[string]any{"from": "2026-02-01", "to": "2026-01-01"}
	if _, code := validateDateRangeField(nil, reversed); code != "option" {
		t.Fatalf("code = %q, want option", code)
	}
	if _, code := validateDateRangeField(nil, map[string]any{"from": "2026-01-01"}); code != "type" {
		t.Fatalf("code = %q, want type", code)
	}
}

func TestValidateQuantityValueField(t *testing.T) {
	value := map[string]any{"value": "2.5", "unit": "kg"}
	v, code := validateQuantityValueField(nil, value)
	if code != "" {
		t.Fatalf("quantity = %v, %q", v, code)
	}
	m := v.(map[string]any)
	if m["unit"] != "kg" || m["value"] != 2.5 {
		t.Fatalf("quantity = %v", m)
	}
	bad := map[string]any{"value": "x", "unit": "kg"}
	if _, code := validateQuantityValueField(nil, bad); code == "" {
		t.Fatal("non-numeric quantity must be refused")
	}
}

func TestValidateLinkField(t *testing.T) {
	for _, good := range []string{"https://example.com/a?b=1", "/shop/produkt", "/_tonkago/document/42"} {
		if v, code := validateLinkField(nil, good); code != "" || v != good {
			t.Fatalf("link %q = %v, %q", good, v, code)
		}
	}
	for _, bad := range []any{"javascript:alert(1)", "example.com", "http://", "", 42, "/has space"} {
		if _, code := validateLinkField(nil, bad); code == "" {
			t.Fatalf("link %v must be refused", bad)
		}
	}
}
