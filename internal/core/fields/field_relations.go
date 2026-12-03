package fields

// FieldRelations references a list of object ids.
const FieldRelations FieldType = "relations"

func validateRelationsField(_ *FieldDefinition, value any) (any, string) {
	return validateIDListValue(value)
}
