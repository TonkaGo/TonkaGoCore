package fields

const FieldGender FieldType = "gender"

func validateGenderField(_ *FieldDefinition, value any) (any, string) {
	text, ok := value.(string)
	if !ok {
		return nil, "type"
	}
	switch text {
	case "male", "female", "other", "unknown":
		return text, ""
	default:
		return nil, "option"
	}
}
