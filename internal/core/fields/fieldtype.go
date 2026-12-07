package fields

import (
	"fmt"
	"sync"
)

// FieldType is a field type of a class definition (ARCHITECTURE.md §7).
// The built-in set lives in one file per type (field_*.go); the registry
// below is the single place that knows them all. Additional custom types
// can register themselves with RegisterFieldType during startup wiring.
type FieldType string

// FieldValidator normalizes one value of a field. It returns the value to
// store and an API error code ("type", "option") on rejection, mirroring
// ARCHITECTURE.md §14.
type FieldValidator func(field *FieldDefinition, value any) (any, string)

// FieldTypeDefinition describes one field type for the registry.
type FieldTypeDefinition struct {
	Type     FieldType
	Validate FieldValidator
	// RequiresOptions marks types whose definitions must carry at least
	// one option (select, multiselect, and fieldcollection).
	RequiresOptions bool
}

var (
	fieldTypeMu       sync.RWMutex
	fieldTypeRegistry = map[FieldType]FieldTypeDefinition{
		FieldInput:               {Type: FieldInput, Validate: validateInputField},
		FieldFirstname:           {Type: FieldFirstname, Validate: validateFirstnameField},
		FieldLastname:            {Type: FieldLastname, Validate: validateLastnameField},
		FieldEmail:               {Type: FieldEmail, Validate: validateEmailField},
		FieldTextarea:            {Type: FieldTextarea, Validate: validateTextareaField},
		FieldWysiwyg:             {Type: FieldWysiwyg, Validate: validateWysiwygField},
		FieldNumber:              {Type: FieldNumber, Validate: validateNumberField},
		FieldCheckbox:            {Type: FieldCheckbox, Validate: validateCheckboxField},
		FieldNewsletterActive:    {Type: FieldNewsletterActive, Validate: validateNewsletterActiveField},
		FieldNewsletterConfirmed: {Type: FieldNewsletterConfirmed, Validate: validateNewsletterConfirmedField},
		FieldGender:              {Type: FieldGender, Validate: validateGenderField},
		FieldDate:                {Type: FieldDate, Validate: validateDateField},
		FieldDateTime:            {Type: FieldDateTime, Validate: validateDateTimeField},
		FieldTime:                {Type: FieldTime, Validate: validateTimeField},
		FieldSelect:              {Type: FieldSelect, Validate: validateSelectField, RequiresOptions: true},
		FieldMultiselect:         {Type: FieldMultiselect, Validate: validateMultiselectField, RequiresOptions: true},
		FieldAsset:               {Type: FieldAsset, Validate: validateAssetField},
		FieldAssets:              {Type: FieldAssets, Validate: validateAssetsField},
		FieldRelation:            {Type: FieldRelation, Validate: validateRelationField},
		FieldRelations:           {Type: FieldRelations, Validate: validateRelationsField},
		FieldCollection:          {Type: FieldCollection, Validate: validateCollectionField, RequiresOptions: true},
	}
)

// RegisterFieldType adds a custom field type. It must be called before
// class definitions are parsed (typically during startup wiring); names
// must be identifiers and duplicates are refused.
func RegisterFieldType(definition FieldTypeDefinition) error {
	if !isIdentifier(string(definition.Type)) {
		return fmt.Errorf("invalid field type name: %s", definition.Type)
	}
	if definition.Validate == nil {
		return fmt.Errorf("field type %s needs a validator", definition.Type)
	}
	fieldTypeMu.Lock()
	defer fieldTypeMu.Unlock()
	if _, exists := fieldTypeRegistry[definition.Type]; exists {
		return fmt.Errorf("field type %s already registered", definition.Type)
	}
	fieldTypeRegistry[definition.Type] = definition
	return nil
}

// FieldTypes returns the names of all registered field types, sorted.
func FieldTypes() []FieldType {
	fieldTypeMu.RLock()
	defer fieldTypeMu.RUnlock()
	names := make([]FieldType, 0, len(fieldTypeRegistry))
	for name := range fieldTypeRegistry {
		names = append(names, name)
	}
	sortFieldTypes(names)
	return names
}

func lookupFieldType(fieldType FieldType) (FieldTypeDefinition, bool) {
	fieldTypeMu.RLock()
	defer fieldTypeMu.RUnlock()
	definition, ok := fieldTypeRegistry[fieldType]
	return definition, ok
}

// LookupFieldType exposes the registry lookup for services that need the
// definition of a field type (e.g. the studio field type list).
func LookupFieldType(fieldType FieldType) (FieldTypeDefinition, bool) {
	return lookupFieldType(fieldType)
}

// ParseFieldType parses a field type from its JSON name.
func ParseFieldType(raw string) (FieldType, error) {
	if _, ok := lookupFieldType(FieldType(raw)); !ok {
		return "", &SchemaError{Kind: KindUnknownFieldType, Value: raw}
	}
	return FieldType(raw), nil
}

func sortFieldTypes(names []FieldType) {
	for i := 1; i < len(names); i++ {
		for j := i; j > 0 && names[j] < names[j-1]; j-- {
			names[j], names[j-1] = names[j-1], names[j]
		}
	}
}
