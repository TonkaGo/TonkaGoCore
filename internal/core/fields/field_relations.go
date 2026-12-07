package fields

// FieldRelations references a list of elements.
const FieldRelations FieldType = "relations"

func validateRelationsField(_ *FieldDefinition, value any) (any, string) {
	items, ok := value.([]any)
	if !ok {
		return nil, "type"
	}
	normalized := make([]any, 0, len(items))
	for _, item := range items {
		reference, code := validateReferenceValue(item)
		if code != "" {
			return nil, code
		}
		normalized = append(normalized, reference)
	}
	return normalized, ""
}
