package fields

import "testing"

func TestCountryFieldValidation(t *testing.T) {
	class := ClassDefinition{Fields: []FieldDefinition{
		{Name: "home", FieldType: FieldCountry},
		{Name: "ships_to", FieldType: FieldCountries},
		{Name: "must_ship", FieldType: FieldCountries, Required: true},
	}}
	value, err := ValidateObjectData(class, map[string]any{
		"home":      "ch",
		"ships_to":  []any{"de", "FR", "de"},
		"must_ship": []any{"CH"},
	}, nil)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	normalized := value.(map[string]any)
	if normalized["home"] != "CH" {
		t.Fatalf("home = %v, want CH", normalized["home"])
	}
	ships := normalized["ships_to"].([]any)
	if len(ships) != 2 || ships[0] != "DE" || ships[1] != "FR" {
		t.Fatalf("ships_to = %v, want [DE FR] (deduped)", ships)
	}
	// Single string normalizes to one-element list for countries.
	value, err = ValidateObjectData(class, map[string]any{"must_ship": "at"}, nil)
	if err != nil {
		t.Fatalf("single string: %v", err)
	}
	if got := value.(map[string]any)["must_ship"]; len(got.([]any)) != 1 || got.([]any)[0] != "AT" {
		t.Fatalf("must_ship = %v", got)
	}
	// Unknown codes are option errors; wrong JSON types are type errors.
	if _, err := ValidateObjectData(class, map[string]any{"home": "XX", "must_ship": []any{"CH"}}, nil); err == nil {
		t.Fatal("unknown code XX accepted")
	}
	if _, err := ValidateObjectData(class, map[string]any{"home": "CH"}, nil); err == nil {
		t.Fatal("missing required countries accepted")
	}
	if _, err := ValidateObjectData(class, map[string]any{"ships_to": 42, "must_ship": []any{"CH"}}, nil); err == nil {
		t.Fatal("numeric countries accepted")
	}
	if !IsCountryCode("DE") || IsCountryCode("XX") || IsCountryCode("D") {
		t.Fatal("IsCountryCode wrong")
	}
	if len(CountryCodes) < 240 {
		t.Fatalf("CountryCodes too short: %d", len(CountryCodes))
	}
}
