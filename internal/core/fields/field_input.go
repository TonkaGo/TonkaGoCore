package fields

// FieldInput is a single-line text field.
const FieldInput FieldType = "input"

func validateInputField(field *FieldDefinition, value any) (any, string) {
	return validateTextField(field, value)
}
