package fields

// FieldRelation references exactly one object by id; the allowed classes
// of the definition are enforced by the service layer when it resolves
// relations.
const FieldRelation FieldType = "relation"

func validateRelationField(_ *FieldDefinition, value any) (any, string) {
	return validateIDValue(value)
}
