package fields

// FieldAsset references exactly one asset by id.
const FieldAsset FieldType = "asset"

func validateAssetField(_ *FieldDefinition, value any) (any, string) {
	return validateIDValue(value)
}
