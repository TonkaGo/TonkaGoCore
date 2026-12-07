package fields

// FieldRelation references an element; legacy numeric values are object IDs.
const FieldRelation FieldType = "relation"

func validateRelationField(_ *FieldDefinition, value any) (any, string) {
	return validateReferenceValue(value)
}
