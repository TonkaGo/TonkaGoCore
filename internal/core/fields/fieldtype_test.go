package fields

import (
	"strings"
	"testing"
)

func TestRegisterCustomFieldType(t *testing.T) {
	err := RegisterFieldType(FieldTypeDefinition{
		Type: "custommarkdown",
		Validate: func(_ *FieldDefinition, value any) (any, string) {
			text, ok := value.(string)
			if !ok {
				return nil, "type"
			}
			return text, ""
		},
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	// Duplicate registration is refused.
	if err := RegisterFieldType(FieldTypeDefinition{Type: "custommarkdown", Validate: func(*FieldDefinition, any) (any, string) { return nil, "" }}); err == nil {
		t.Fatal("duplicate registration must fail")
	}
	// Invalid names are refused.
	if err := RegisterFieldType(FieldTypeDefinition{Type: "bad name", Validate: func(*FieldDefinition, any) (any, string) { return nil, "" }}); err == nil {
		t.Fatal("invalid name must fail")
	}

	parsed, err := ParseFieldType("custommarkdown")
	if err != nil || parsed != "custommarkdown" {
		t.Fatalf("ParseFieldType(custommarkdown) = %q, %v", parsed, err)
	}

	definition, err := ParseClassDefinition(jsonValue(t, `{
		"fields": [ { "name": "body", "type": "custommarkdown" } ]
	}`))
	if err != nil {
		t.Fatalf("parse with custom type: %v", err)
	}
	normalized, err := ValidateObjectData(definition, jsonValue(t, `{"body": "# Titel"}`), nil)
	if err != nil {
		t.Fatalf("validate with custom type: %v", err)
	}
	if got := normalized.(map[string]any)["body"]; got != "# Titel" {
		t.Fatalf("custom type value = %v", got)
	}

	found := false
	for _, fieldType := range FieldTypes() {
		if fieldType == "custommarkdown" {
			found = true
		}
	}
	if !found {
		t.Fatal("custom type must be listed")
	}
}

func TestBuiltinFieldTypesAreRegistered(t *testing.T) {
	want := []FieldType{
		FieldInput, FieldFirstname, FieldLastname, FieldEmail, FieldTextarea, FieldWysiwyg,
		FieldNumber, FieldCheckbox, FieldNewsletterActive, FieldNewsletterConfirmed, FieldGender,
		FieldDate, FieldDateTime, FieldTime, FieldSelect, FieldMultiselect,
		FieldAsset, FieldAssets, FieldRelation, FieldRelations,
		FieldCountry, FieldCountries, FieldPassword, FieldSlider, FieldColor,
		FieldURLSlug, FieldLanguage, FieldLanguages, FieldDateRange, FieldQuantityValue, FieldLink,
	}
	for _, fieldType := range want {
		if _, err := ParseFieldType(string(fieldType)); err != nil {
			t.Fatalf("%s must be registered: %v", fieldType, err)
		}
	}
	if _, err := ParseFieldType("does-not-exist"); err == nil {
		t.Fatal("unknown type must be refused")
	} else if !strings.Contains(err.Error(), "unknown field type") {
		t.Fatalf("error message = %v", err)
	}
}

func TestReferenceListFieldsUseReferenceEditor(t *testing.T) {
	for _, fieldType := range []FieldType{FieldAssets, FieldRelations} {
		definition, ok := LookupFieldType(fieldType)
		if !ok {
			t.Fatalf("%s must be registered", fieldType)
		}
		if definition.EditorKind != EditorKindReference {
			t.Errorf("%s editor kind = %q, want %q", fieldType, definition.EditorKind, EditorKindReference)
		}
	}

	collection, ok := LookupFieldType(FieldCollection)
	if !ok || collection.EditorKind != EditorKindCollection {
		t.Fatalf("fieldcollection editor kind = %+v, want %q", collection, EditorKindCollection)
	}
}
