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

// Editor kinds select the generic studio widget of a field type
// (ARCHITECTURE.md §Erweiterbarkeit); unknown or custom kinds render
// with the fallback widget.
const (
	EditorKindText       = "text"
	EditorKindTextarea   = "textarea"
	EditorKindWysiwyg    = "wysiwyg"
	EditorKindSelect     = "select"
	EditorKindCheckbox   = "checkbox"
	EditorKindDate       = "date"
	EditorKindNumber     = "number"
	EditorKindReference  = "reference"
	EditorKindCollection = "collection"
	EditorKindCountry    = "country"
	EditorKindCountries  = "countries"
	EditorKindPassword   = "password"
	EditorKindSlider     = "slider"
	EditorKindColor      = "color"
	EditorKindLanguage   = "language"
	EditorKindLanguages  = "languages"
	EditorKindDateRange  = "daterange"
	EditorKindQuantity   = "quantityvalue"
	EditorKindLink       = "link"
)

// FieldTypeDefinition describes one field type for the registry.
type FieldTypeDefinition struct {
	Type     FieldType
	Validate FieldValidator
	// RequiresOptions marks types whose definitions must carry at least
	// one option (select, multiselect, and fieldcollection).
	RequiresOptions bool
	// Presentation metadata for the studio field type list and the
	// generic object editor widgets. Empty Label/Group fall back to the
	// name and the "Weitere" group; empty EditorKind falls back to the
	// text widget.
	Label      string
	Group      string
	EditorKind string
}

var (
	fieldTypeMu       sync.RWMutex
	fieldTypeRegistry = map[FieldType]FieldTypeDefinition{
		FieldInput:               {Type: FieldInput, Validate: validateInputField, Label: "Eingabe", Group: "Standard", EditorKind: EditorKindText},
		FieldFirstname:           {Type: FieldFirstname, Validate: validateFirstnameField, Label: "Vorname", Group: "Standard", EditorKind: EditorKindText},
		FieldLastname:            {Type: FieldLastname, Validate: validateLastnameField, Label: "Nachname", Group: "Standard", EditorKind: EditorKindText},
		FieldEmail:               {Type: FieldEmail, Validate: validateEmailField, Label: "E-Mail", Group: "Standard", EditorKind: EditorKindText},
		FieldTextarea:            {Type: FieldTextarea, Validate: validateTextareaField, Label: "Text (mehrzeilig)", Group: "Standard", EditorKind: EditorKindTextarea},
		FieldWysiwyg:             {Type: FieldWysiwyg, Validate: validateWysiwygField, Label: "WYSIWYG", Group: "Standard", EditorKind: EditorKindWysiwyg},
		FieldNumber:              {Type: FieldNumber, Validate: validateNumberField, Label: "Zahl", Group: "Standard", EditorKind: EditorKindNumber},
		FieldCheckbox:            {Type: FieldCheckbox, Validate: validateCheckboxField, Label: "Checkbox", Group: "Standard", EditorKind: EditorKindCheckbox},
		FieldNewsletterActive:    {Type: FieldNewsletterActive, Validate: validateNewsletterActiveField, Label: "Newsletter-Abonnent", Group: "Standard", EditorKind: EditorKindCheckbox},
		FieldNewsletterConfirmed: {Type: FieldNewsletterConfirmed, Validate: validateNewsletterConfirmedField, Label: "Newsletter bestätigt", Group: "Standard", EditorKind: EditorKindCheckbox},
		FieldGender:              {Type: FieldGender, Validate: validateGenderField, Label: "Anrede", Group: "Standard", EditorKind: EditorKindSelect},
		FieldDate:                {Type: FieldDate, Validate: validateDateField, Label: "Datum", Group: "Standard", EditorKind: EditorKindDate},
		FieldDateTime:            {Type: FieldDateTime, Validate: validateDateTimeField, Label: "Datum und Zeit", Group: "Standard", EditorKind: EditorKindDate},
		FieldTime:                {Type: FieldTime, Validate: validateTimeField, Label: "Zeit", Group: "Standard", EditorKind: EditorKindDate},
		FieldSelect:              {Type: FieldSelect, Validate: validateSelectField, RequiresOptions: true, Label: "Auswahl", Group: "Standard", EditorKind: EditorKindSelect},
		FieldMultiselect:         {Type: FieldMultiselect, Validate: validateMultiselectField, RequiresOptions: true, Label: "Mehrfachauswahl", Group: "Standard", EditorKind: EditorKindSelect},
		FieldCountry:             {Type: FieldCountry, Validate: validateCountryField, Label: "Land", Group: "Standard", EditorKind: EditorKindCountry},
		FieldCountries:           {Type: FieldCountries, Validate: validateCountriesField, Label: "Länder", Group: "Standard", EditorKind: EditorKindCountries},
		FieldAsset:               {Type: FieldAsset, Validate: validateAssetField, Label: "Asset", Group: "Standard", EditorKind: EditorKindReference},
		FieldAssets:              {Type: FieldAssets, Validate: validateAssetsField, Label: "Assets", Group: "Standard", EditorKind: EditorKindReference},
		FieldRelation:            {Type: FieldRelation, Validate: validateRelationField, Label: "Referenz", Group: "Standard", EditorKind: EditorKindReference},
		FieldRelations:           {Type: FieldRelations, Validate: validateRelationsField, Label: "Referenzen", Group: "Standard", EditorKind: EditorKindReference},
		FieldCollection:          {Type: FieldCollection, Validate: validateCollectionField, RequiresOptions: true, Label: "Feldsammlung", Group: "Standard", EditorKind: EditorKindCollection},
		FieldPassword:            {Type: FieldPassword, Validate: validatePasswordField, Label: "Passwort", Group: "Standard", EditorKind: EditorKindPassword},
		FieldSlider:              {Type: FieldSlider, Validate: validateSliderField, Label: "Regler", Group: "Zahlen", EditorKind: EditorKindSlider},
		FieldColor:               {Type: FieldColor, Validate: validateColorField, Label: "Farbe (RGBA)", Group: "Standard", EditorKind: EditorKindColor},
		FieldURLSlug:             {Type: FieldURLSlug, Validate: validateURLSlugField, Label: "URL-Slug", Group: "Standard", EditorKind: EditorKindText},
		FieldLanguage:            {Type: FieldLanguage, Validate: validateLanguageField, Label: "Sprache", Group: "Standard", EditorKind: EditorKindLanguage},
		FieldLanguages:           {Type: FieldLanguages, Validate: validateLanguagesField, Label: "Sprachen", Group: "Standard", EditorKind: EditorKindLanguages},
		FieldDateRange:           {Type: FieldDateRange, Validate: validateDateRangeField, Label: "Datumsbereich", Group: "Datum", EditorKind: EditorKindDateRange},
		FieldQuantityValue:       {Type: FieldQuantityValue, Validate: validateQuantityValueField, Label: "Messwert mit Einheit", Group: "Zahlen", EditorKind: EditorKindQuantity},
		FieldLink:                {Type: FieldLink, Validate: validateLinkField, Label: "Link", Group: "Standard", EditorKind: EditorKindLink},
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
