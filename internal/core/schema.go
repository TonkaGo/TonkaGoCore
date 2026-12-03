package core

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// SchemaError kinds (machine-readable, see Error() for the messages).
const (
	KindNotAnObject      = "not_an_object"
	KindInvalidClassName = "invalid_class_name"
	KindInvalidFieldName = "invalid_field_name"
	KindMissingProperty  = "missing_property"
	KindInvalidProperty  = "invalid_property"
	KindUnknownProperty  = "unknown_property"
	KindUnknownFieldType = "unknown_field_type"
	KindDuplicateField   = "duplicate_field"
	KindMissingOptions   = "missing_options"
	KindReservedField    = "reserved_field_name"
)

// SchemaError reports a problem while parsing a class definition.
type SchemaError struct {
	Kind     string
	Property string
	Context  string
	Value    string
}

func (e *SchemaError) Error() string {
	switch e.Kind {
	case KindNotAnObject:
		return "class definition must be a JSON object"
	case KindInvalidClassName:
		return "invalid class name: " + e.Value
	case KindInvalidFieldName:
		return "invalid field name: " + e.Value
	case KindMissingProperty:
		return "missing required property: " + e.Property
	case KindInvalidProperty:
		return fmt.Sprintf("invalid property '%s': %s", e.Property, e.Context)
	case KindUnknownProperty:
		return fmt.Sprintf("unknown property '%s' in %s", e.Property, e.Context)
	case KindUnknownFieldType:
		return "unknown field type: " + e.Value
	case KindDuplicateField:
		return "duplicate field: " + e.Value
	case KindMissingOptions:
		return "field type " + e.Value + " requires at least one option"
	case KindReservedField:
		return "reserved field name: " + e.Value
	default:
		return "schema error: " + e.Kind
	}
}

// FieldType is a field type supported in v1 (ARCHITECTURE.md §7).
type FieldType string

const (
	FieldInput       FieldType = "input"
	FieldTextarea    FieldType = "textarea"
	FieldWysiwyg     FieldType = "wysiwyg"
	FieldNumber      FieldType = "number"
	FieldCheckbox    FieldType = "checkbox"
	FieldDate        FieldType = "date"
	FieldSelect      FieldType = "select"
	FieldMultiselect FieldType = "multiselect"
	FieldAsset       FieldType = "asset"
	FieldAssets      FieldType = "assets"
	FieldRelation    FieldType = "relation"
	FieldRelations   FieldType = "relations"
)

// ParseFieldType parses a field type from its JSON name.
func ParseFieldType(raw string) (FieldType, error) {
	switch raw {
	case "input":
		return FieldInput, nil
	case "textarea":
		return FieldTextarea, nil
	case "wysiwyg":
		return FieldWysiwyg, nil
	case "number":
		return FieldNumber, nil
	case "checkbox":
		return FieldCheckbox, nil
	case "date":
		return FieldDate, nil
	case "select":
		return FieldSelect, nil
	case "multiselect":
		return FieldMultiselect, nil
	case "asset":
		return FieldAsset, nil
	case "assets":
		return FieldAssets, nil
	case "relation":
		return FieldRelation, nil
	case "relations":
		return FieldRelations, nil
	default:
		return "", &SchemaError{Kind: KindUnknownFieldType, Value: raw}
	}
}

// FieldDefinition is one field of a class definition.
type FieldDefinition struct {
	Name           string
	FieldType      FieldType
	Required       bool
	Localized      bool
	Options        []string
	AllowedClasses []string
	Allowed        []string
}

// ClassDefinition is a parsed class definition (ARCHITECTURE.md §7).
type ClassDefinition struct {
	Name   string
	Fields []FieldDefinition
}

// reservedFieldNames collide with columns of the objects table.
var reservedFieldNames = []string{
	"id",
	"parent_id",
	"key",
	"path",
	"type",
	"class_id",
	"published",
	"data",
	"sort_index",
	"created_by",
	"created_at",
	"updated_at",
}

func isIdentifier(raw string) bool {
	if len(raw) == 0 {
		return false
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		asciiLetter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		asciiDigit := c >= '0' && c <= '9'
		if i == 0 {
			if !asciiLetter && c != '_' {
				return false
			}
			continue
		}
		if !asciiLetter && !asciiDigit && c != '_' {
			return false
		}
	}
	return true
}

func isClassName(raw string) bool {
	if len(raw) == 0 {
		return false
	}
	c := raw[0]
	asciiLetter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	if !asciiLetter {
		return false
	}
	return isIdentifier(raw)
}

// parseU32 mirrors Rust's u32::from_str, which accepts a leading '+'.
func parseU32(s string) (uint32, bool) {
	s = strings.TrimPrefix(s, "+")
	n, err := strconv.ParseUint(s, 10, 32)
	if err != nil {
		return 0, false
	}
	return uint32(n), true
}

func isISODate(raw string) bool {
	if len(raw) != 10 || raw[4] != '-' || raw[7] != '-' {
		return false
	}
	year, okYear := parseU32(raw[0:4])
	month, okMonth := parseU32(raw[5:7])
	day, okDay := parseU32(raw[8:10])
	if !okYear || !okMonth || !okDay {
		return false
	}
	if month < 1 || month > 12 {
		return false
	}
	leap := year%4 == 0 && (year%100 != 0 || year%400 == 0)
	var days uint32
	switch month {
	case 1, 3, 5, 7, 8, 10, 12:
		days = 31
	case 4, 6, 9, 11:
		days = 30
	case 2:
		if leap {
			days = 29
		} else {
			days = 28
		}
	}
	return day >= 1 && day <= days
}

func invalidProperty(property, context string) *SchemaError {
	return &SchemaError{Kind: KindInvalidProperty, Property: property, Context: context}
}

func parseStringArray(value any, context, property string) ([]string, error) {
	array, ok := value.([]any)
	if !ok {
		return nil, invalidProperty(property, context+" must be an array")
	}
	items := make([]string, 0, len(array))
	for _, item := range array {
		text, ok := item.(string)
		if !ok {
			return nil, invalidProperty(property, context+" entries must be strings")
		}
		items = append(items, text)
	}
	return items, nil
}

func parseBool(value any, context, property string) (bool, error) {
	flag, ok := value.(bool)
	if !ok {
		return false, invalidProperty(property, context+" must be a boolean")
	}
	return flag, nil
}

func ensureKnownKeys(object map[string]any, known []string, context string) error {
	for _, key := range sortedStringKeys(object) {
		if !slices.Contains(known, key) {
			return &SchemaError{Kind: KindUnknownProperty, Property: key, Context: context}
		}
	}
	return nil
}

func sortedStringKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// ParseClassDefinition parses a class definition from its JSON representation.
// The input must be a value decoded with json.Decoder.UseNumber.
func ParseClassDefinition(raw any) (ClassDefinition, error) {
	object, ok := raw.(map[string]any)
	if !ok {
		return ClassDefinition{}, &SchemaError{Kind: KindNotAnObject}
	}
	if err := ensureKnownKeys(object, []string{"name", "fields"}, "class definition"); err != nil {
		return ClassDefinition{}, err
	}

	var name string
	if value, present := object["name"]; present {
		text, ok := value.(string)
		if !ok {
			return ClassDefinition{}, &SchemaError{Kind: KindNotAnObject}
		}
		if !isClassName(text) {
			return ClassDefinition{}, &SchemaError{Kind: KindInvalidClassName, Value: text}
		}
		name = text
	}

	fieldsValue, present := object["fields"]
	if !present {
		return ClassDefinition{}, &SchemaError{Kind: KindMissingProperty, Property: "fields"}
	}
	entries, ok := fieldsValue.([]any)
	if !ok {
		return ClassDefinition{}, invalidProperty("fields", "must be an array")
	}

	fields := make([]FieldDefinition, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for index, entry := range entries {
		field, err := parseField(entry, index)
		if err != nil {
			return ClassDefinition{}, err
		}
		if seen[field.Name] {
			return ClassDefinition{}, &SchemaError{Kind: KindDuplicateField, Value: field.Name}
		}
		seen[field.Name] = true
		fields = append(fields, field)
	}

	return ClassDefinition{Name: name, Fields: fields}, nil
}

func parseField(raw any, index int) (FieldDefinition, error) {
	context := fmt.Sprintf("field #%d", index)
	object, ok := raw.(map[string]any)
	if !ok {
		return FieldDefinition{}, &SchemaError{Kind: KindNotAnObject}
	}
	if err := ensureKnownKeys(object, []string{
		"name", "type", "required", "localized", "options", "allowed_classes", "allowed",
	}, context); err != nil {
		return FieldDefinition{}, err
	}

	nameValue, present := object["name"]
	if !present {
		return FieldDefinition{}, &SchemaError{Kind: KindMissingProperty, Property: "name"}
	}
	name, ok := nameValue.(string)
	if !ok {
		return FieldDefinition{}, &SchemaError{Kind: KindMissingProperty, Property: "name"}
	}
	if !isIdentifier(name) {
		return FieldDefinition{}, &SchemaError{Kind: KindInvalidFieldName, Value: name}
	}
	if slices.Contains(reservedFieldNames, name) {
		return FieldDefinition{}, &SchemaError{Kind: KindReservedField, Value: name}
	}

	typeValue, present := object["type"]
	if !present {
		return FieldDefinition{}, &SchemaError{Kind: KindMissingProperty, Property: "type"}
	}
	typeName, ok := typeValue.(string)
	if !ok {
		return FieldDefinition{}, &SchemaError{Kind: KindMissingProperty, Property: "type"}
	}
	fieldType, err := ParseFieldType(typeName)
	if err != nil {
		return FieldDefinition{}, err
	}

	var required, localized bool
	var options, allowedClasses, allowed []string
	if value, present := object["required"]; present {
		if required, err = parseBool(value, context, "required"); err != nil {
			return FieldDefinition{}, err
		}
	}
	if value, present := object["localized"]; present {
		if localized, err = parseBool(value, context, "localized"); err != nil {
			return FieldDefinition{}, err
		}
	}
	if value, present := object["options"]; present {
		if options, err = parseStringArray(value, context, "options"); err != nil {
			return FieldDefinition{}, err
		}
	}
	if value, present := object["allowed_classes"]; present {
		if allowedClasses, err = parseStringArray(value, context, "allowed_classes"); err != nil {
			return FieldDefinition{}, err
		}
	}
	if value, present := object["allowed"]; present {
		if allowed, err = parseStringArray(value, context, "allowed"); err != nil {
			return FieldDefinition{}, err
		}
	}

	if (fieldType == FieldSelect || fieldType == FieldMultiselect) && len(options) == 0 {
		return FieldDefinition{}, &SchemaError{Kind: KindMissingOptions, Value: string(fieldType)}
	}

	return FieldDefinition{
		Name:           name,
		FieldType:      fieldType,
		Required:       required,
		Localized:      localized,
		Options:        options,
		AllowedClasses: allowedClasses,
		Allowed:        allowed,
	}, nil
}

// Field looks up a field by name.
func (c ClassDefinition) Field(name string) *FieldDefinition {
	for i := range c.Fields {
		if c.Fields[i].Name == name {
			return &c.Fields[i]
		}
	}
	return nil
}

// FieldNames returns the names of all fields, in definition order.
func (c ClassDefinition) FieldNames() []string {
	names := make([]string, 0, len(c.Fields))
	for i := range c.Fields {
		names = append(names, c.Fields[i].Name)
	}
	return names
}

// ValidationErrors holds field-level validation errors, keyed by field name
// (ARCHITECTURE.md §14 error format).
type ValidationErrors struct {
	fields map[string][]string
}

// Push records an error code for a field.
func (v *ValidationErrors) Push(field, code string) {
	if v.fields == nil {
		v.fields = make(map[string][]string)
	}
	v.fields[field] = append(v.fields[field], code)
}

// IsEmpty reports whether no errors were recorded.
func (v *ValidationErrors) IsEmpty() bool {
	return len(v.fields) == 0
}

// Fields returns the error map as sent in API responses.
func (v *ValidationErrors) Fields() map[string][]string {
	out := make(map[string][]string, len(v.fields))
	for field, codes := range v.fields {
		out[field] = slices.Clone(codes)
	}
	return out
}

func (v *ValidationErrors) Error() string {
	parts := make([]string, 0, len(v.fields))
	for _, field := range sortedStringKeys(v.fields) {
		parts = append(parts, field+": "+strings.Join(v.fields[field], ", "))
	}
	return strings.Join(parts, "; ")
}

func isEmptyValue(value any) bool {
	switch v := value.(type) {
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	case bool:
		return !v
	default:
		return false
	}
}

func validateID(value any) (any, string) {
	var id int64
	switch v := value.(type) {
	case json.Number:
		parsed, err := v.Int64()
		if err != nil {
			return nil, "type"
		}
		id = parsed
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			return nil, "type"
		}
		id = parsed
	default:
		return nil, "type"
	}
	if id >= 1 {
		return id, ""
	}
	return nil, "type"
}

func validateScalar(field *FieldDefinition, value any) (any, string) {
	switch field.FieldType {
	case FieldInput, FieldTextarea, FieldWysiwyg:
		text, ok := value.(string)
		if !ok {
			return nil, "type"
		}
		return text, ""

	case FieldNumber:
		switch v := value.(type) {
		case json.Number:
			return v, ""
		case string:
			trimmed := strings.TrimSpace(v)
			if parsed, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
				return parsed, ""
			}
			parsed, err := strconv.ParseFloat(trimmed, 64)
			if err != nil || math.IsInf(parsed, 0) || math.IsNaN(parsed) {
				return nil, "type"
			}
			return parsed, ""
		default:
			return nil, "type"
		}

	case FieldCheckbox:
		switch v := value.(type) {
		case bool:
			return v, ""
		case string:
			switch strings.ToLower(strings.TrimSpace(v)) {
			case "true", "on", "1":
				return true, ""
			case "false", "0", "":
				return false, ""
			default:
				return nil, "type"
			}
		default:
			return nil, "type"
		}

	case FieldDate:
		text, ok := value.(string)
		if !ok || !isISODate(text) {
			return nil, "type"
		}
		return text, ""

	case FieldSelect:
		text, ok := value.(string)
		if !ok {
			return nil, "type"
		}
		if slices.Contains(field.Options, text) {
			return text, ""
		}
		return nil, "option"

	case FieldMultiselect:
		var items []any
		switch v := value.(type) {
		case string:
			items = []any{v}
		case []any:
			items = v
		default:
			return nil, "type"
		}
		normalized := make([]any, 0, len(items))
		for _, item := range items {
			text, ok := item.(string)
			if !ok {
				return nil, "type"
			}
			if !slices.Contains(field.Options, text) {
				return nil, "option"
			}
			normalized = append(normalized, text)
		}
		return normalized, ""

	case FieldAsset, FieldRelation:
		return validateID(value)

	case FieldAssets, FieldRelations:
		items, ok := value.([]any)
		if !ok {
			return nil, "type"
		}
		normalized := make([]any, 0, len(items))
		for _, item := range items {
			id, code := validateID(item)
			if code != "" {
				return nil, code
			}
			normalized = append(normalized, id)
		}
		return normalized, ""
	}
	return nil, "type"
}

// ValidateObjectData validates object data against a class definition and
// returns the normalized value to store (ARCHITECTURE.md §7).
//
// data must be a value decoded with json.Decoder.UseNumber. languages
// restricts the accepted keys of localized fields; an empty slice accepts
// any language key.
func ValidateObjectData(definition ClassDefinition, data any, languages []string) (any, error) {
	errs := &ValidationErrors{}

	source, ok := data.(map[string]any)
	if !ok {
		errs.Push("$", "type")
		return nil, errs
	}

	for _, key := range sortedStringKeys(source) {
		if definition.Field(key) == nil {
			errs.Push(key, "unknown_field")
		}
	}

	normalized := make(map[string]any, len(definition.Fields))
	for i := range definition.Fields {
		field := &definition.Fields[i]
		raw, present := source[field.Name]
		if !present || raw == nil {
			if field.Required {
				errs.Push(field.Name, "required")
			}
			continue
		}

		if field.Localized {
			languagesMap, ok := raw.(map[string]any)
			if !ok {
				errs.Push(field.Name, "type")
				continue
			}
			languageValues := make(map[string]any, len(languagesMap))
			hasValue := false
			for _, language := range sortedStringKeys(languagesMap) {
				value := languagesMap[language]
				if len(languages) > 0 && !slices.Contains(languages, language) {
					errs.Push(field.Name, "unknown_language")
					continue
				}
				if value == nil {
					continue
				}
				normalizedValue, code := validateScalar(field, value)
				if code != "" {
					errs.Push(field.Name, code)
					continue
				}
				if !isEmptyValue(normalizedValue) {
					hasValue = true
				}
				languageValues[language] = normalizedValue
			}
			if len(languageValues) > 0 {
				if field.Required && !hasValue {
					errs.Push(field.Name, "required")
				} else {
					normalized[field.Name] = languageValues
				}
			} else if field.Required {
				errs.Push(field.Name, "required")
			}
			continue
		}

		normalizedValue, code := validateScalar(field, raw)
		if code != "" {
			errs.Push(field.Name, code)
			continue
		}
		if field.Required && isEmptyValue(normalizedValue) {
			errs.Push(field.Name, "required")
		} else {
			normalized[field.Name] = normalizedValue
		}
	}

	if errs.IsEmpty() {
		return normalized, nil
	}
	return nil, errs
}
