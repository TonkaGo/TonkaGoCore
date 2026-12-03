package fields

// FieldAssets references a list of asset ids.
const FieldAssets FieldType = "assets"

func validateAssetsField(_ *FieldDefinition, value any) (any, string) {
	return validateIDListValue(value)
}
