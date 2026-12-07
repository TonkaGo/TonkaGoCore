package fields

import "slices"

// Shared validators for the built-in field types. Each field type lives in
// its own file; the helpers below are the pieces several of them reuse.

// validateTextField accepts any string (input, textarea, wysiwyg).
func validateTextField(_ *FieldDefinition, value any) (any, string) {
	text, ok := value.(string)
	if !ok {
		return nil, "type"
	}
	return text, ""
}

// validateIDValue accepts an integer JSON number or a numeric string of at
// least 1 (asset and relation single values).
func validateIDValue(value any) (any, string) {
	return validateID(value)
}

func validateReferenceValue(value any) (any, string) {
	reference, ok := value.(map[string]any)
	if !ok {
		return validateIDValue(value)
	}
	if len(reference) != 2 {
		return nil, "type"
	}
	kind, ok := reference["type"].(string)
	if !ok || !slices.Contains([]string{"object", "asset", "document"}, kind) {
		return nil, "type"
	}
	id, code := validateIDValue(reference["id"])
	if code != "" {
		return nil, code
	}
	return map[string]any{"type": kind, "id": id}, ""
}

// validateIDListValue requires an array of ids (assets and relations).
func validateIDListValue(value any) (any, string) {
	items, ok := value.([]any)
	if !ok {
		return nil, "type"
	}
	normalized := make([]any, 0, len(items))
	for _, item := range items {
		id, code := validateIDValue(item)
		if code != "" {
			return nil, code
		}
		normalized = append(normalized, id)
	}
	return normalized, ""
}

// validateOptionValue checks a string against the field options (select).
func validateOptionValue(field *FieldDefinition, value any) (any, string) {
	text, ok := value.(string)
	if !ok {
		return nil, "type"
	}
	for _, option := range field.Options {
		if option == text {
			return text, ""
		}
	}
	return nil, "option"
}
