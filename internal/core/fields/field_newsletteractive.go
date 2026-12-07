package fields

const FieldNewsletterActive FieldType = "newsletteractive"

func validateNewsletterActiveField(field *FieldDefinition, value any) (any, string) {
	return validateCheckboxField(field, value)
}
