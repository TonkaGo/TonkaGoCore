package fields

import (
	"reflect"
	"testing"
)

func TestExtendedSimpleFieldValidators(t *testing.T) {
	tests := []struct {
		name  string
		field FieldDefinition
		value any
		valid bool
	}{
		{name: "date time", field: FieldDefinition{FieldType: FieldDateTime}, value: "2026-12-07T12:45", valid: true},
		{name: "date time with seconds", field: FieldDefinition{FieldType: FieldDateTime}, value: "2026-12-07T12:45:59", valid: true},
		{name: "invalid date time", field: FieldDefinition{FieldType: FieldDateTime}, value: "2026-02-30T12:45"},
		{name: "time", field: FieldDefinition{FieldType: FieldTime}, value: "23:59", valid: true},
		{name: "time with seconds", field: FieldDefinition{FieldType: FieldTime}, value: "23:59:58", valid: true},
		{name: "invalid time", field: FieldDefinition{FieldType: FieldTime}, value: "24:00"},
		{name: "valid email", field: FieldDefinition{FieldType: FieldEmail}, value: "editor@example.org", valid: true},
		{name: "reject email display name", field: FieldDefinition{FieldType: FieldEmail}, value: "Editor <editor@example.org>"},
		{name: "invalid email", field: FieldDefinition{FieldType: FieldEmail}, value: "not-an-email"},
		{name: "first name", field: FieldDefinition{FieldType: FieldFirstname}, value: "Ada", valid: true},
		{name: "last name", field: FieldDefinition{FieldType: FieldLastname}, value: "Lovelace", valid: true},
		{name: "newsletter active", field: FieldDefinition{FieldType: FieldNewsletterActive}, value: true, valid: true},
		{name: "newsletter confirmed", field: FieldDefinition{FieldType: FieldNewsletterConfirmed}, value: "false", valid: true},
		{name: "gender", field: FieldDefinition{FieldType: FieldGender}, value: "other", valid: true},
		{name: "invalid gender", field: FieldDefinition{FieldType: FieldGender}, value: "invalid"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			definition, ok := lookupFieldType(test.field.FieldType)
			if !ok {
				t.Fatalf("field type %q is not registered", test.field.FieldType)
			}
			normalized, code := definition.Validate(&test.field, test.value)
			if test.valid && code != "" {
				t.Fatalf("validation code = %q, want success", code)
			}
			if !test.valid && code == "" {
				t.Fatalf("normalized = %v, want validation error", normalized)
			}
		})
	}
}

// An editor sends an empty text for a cleared input. An optional field is
// then unset, a required one blocks publishing, and other texts stay checked.
func TestClearedInput(t *testing.T) {
	for _, kind := range []FieldType{FieldEmail, FieldDate, FieldDateTime, FieldTime, FieldSelect, FieldGender, FieldCountry, FieldNumber, FieldColor} {
		for _, localized := range []bool{false, true} {
			class := ClassDefinition{Fields: []FieldDefinition{{Name: "a", FieldType: kind, Options: []string{"x"}, Localized: localized}}}
			value := func(text string) map[string]any {
				if localized {
					return map[string]any{"a": map[string]any{"de": text}}
				}
				return map[string]any{"a": text}
			}
			got, err := ValidateObjectData(class, value(""), nil)
			if err != nil || !reflect.DeepEqual(got, map[string]any{}) {
				t.Errorf("%s (localized %v): %v, %v", kind, localized, got, err)
			}
			if _, err := ValidateDraftObjectData(class, value("?"), nil); err == nil {
				t.Errorf("%s (localized %v): an invalid value is accepted", kind, localized)
			}
			class.Fields[0].Required = true
			if _, err := ValidateDraftObjectData(class, value(""), nil); err != nil {
				t.Errorf("%s (localized %v): draft = %v", kind, localized, err)
			}
			if _, err := ValidateObjectData(class, value(""), nil); err == nil {
				t.Errorf("%s (localized %v): a required field can be empty", kind, localized)
			}
		}
	}
	class := ClassDefinition{Fields: []FieldDefinition{{Name: "a", FieldType: FieldInput}, {Name: "b", FieldType: FieldEmail}}}
	if got, err := ValidateObjectData(class, map[string]any{"a": "", "b": " ada@example.org "}, nil); err != nil || !reflect.DeepEqual(got, map[string]any{"a": "", "b": "ada@example.org"}) {
		t.Errorf("text and email = %v, %v", got, err)
	}
	// A variant that clears a value must not inherit it again.
	_, own, err := ValidateInheritedObjectData(class, map[string]any{"b": "ada@example.org"}, map[string]any{"b": ""}, nil)
	if value, kept := own["b"]; err != nil || !kept || value != nil {
		t.Errorf("own = %v, %v", own, err)
	}
}
