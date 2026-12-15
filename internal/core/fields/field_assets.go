package fields

// FieldAssets references a list of asset ids.
const FieldAssets FieldType = "assets"

func validateAssetsField(def *FieldDefinition, value any) (any, string) {
	if def != nil && def.MaxItems > 0 {
		if items, ok := value.([]any); ok && len(items) > def.MaxItems {
			return nil, "too_many"
		}
	}
	return validateIDListValue(value)
}
