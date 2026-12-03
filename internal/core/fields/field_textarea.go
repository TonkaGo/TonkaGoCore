package fields

// FieldTextarea is a multi-line plain text field.
const FieldTextarea FieldType = "textarea"

func validateTextareaField(field *FieldDefinition, value any) (any, string) {
	return validateTextField(field, value)
}
