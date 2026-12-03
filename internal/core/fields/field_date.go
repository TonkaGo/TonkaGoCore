package fields

// FieldDate is a calendar date in ISO format (YYYY-MM-DD).
const FieldDate FieldType = "date"

func validateDateField(_ *FieldDefinition, value any) (any, string) {
	text, ok := value.(string)
	if !ok || !isISODate(text) {
		return nil, "type"
	}
	return text, ""
}
