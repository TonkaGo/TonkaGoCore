package fields

// FieldMultiselect is a set of choices from the field options; a single
// string is normalized into a one-element array.
const FieldMultiselect FieldType = "multiselect"

func validateMultiselectField(field *FieldDefinition, value any) (any, string) {
	var items []any
	switch typed := value.(type) {
	case string:
		items = []any{typed}
	case []any:
		items = typed
	default:
		return nil, "type"
	}
	normalized := make([]any, 0, len(items))
	for _, item := range items {
		option, code := validateOptionValue(field, item)
		if code != "" {
			return nil, code
		}
		normalized = append(normalized, option)
	}
	return normalized, ""
}
