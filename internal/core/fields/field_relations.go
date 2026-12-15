package fields

// FieldRelations references a list of elements.
const FieldRelations FieldType = "relations"

// maxRelations bounds the per-item target lookups one save can
// trigger (duplicates are deduplicated again in the service check).
const maxRelations = 10000

func validateRelationsField(def *FieldDefinition, value any) (any, string) {
	items, ok := value.([]any)
	if !ok {
		return nil, "type"
	}
	if len(items) > maxRelations {
		return nil, "too_many"
	}
	if def != nil && def.MaxItems > 0 && len(items) > def.MaxItems {
		return nil, "too_many"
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
