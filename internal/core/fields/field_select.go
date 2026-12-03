package fields

// FieldSelect is a single choice from the field options.
const FieldSelect FieldType = "select"

func validateSelectField(field *FieldDefinition, value any) (any, string) {
	return validateOptionValue(field, value)
}
