package fields

const FieldNewsletterConfirmed FieldType = "newsletterconfirmed"

func validateNewsletterConfirmedField(field *FieldDefinition, value any) (any, string) {
	return validateCheckboxField(field, value)
}
