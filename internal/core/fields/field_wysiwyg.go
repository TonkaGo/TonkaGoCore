package fields

// FieldWysiwyg is a rich text field; sanitization happens on save in the
// service layer, the validator only enforces the string type here.
const FieldWysiwyg FieldType = "wysiwyg"

func validateWysiwygField(field *FieldDefinition, value any) (any, string) {
	return validateTextField(field, value)
}
