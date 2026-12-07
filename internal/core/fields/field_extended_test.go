package fields

import "testing"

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
