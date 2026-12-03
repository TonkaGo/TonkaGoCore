package fields

import "strings"

// FieldCheckbox is a boolean field; HTML form values are accepted.
const FieldCheckbox FieldType = "checkbox"

func validateCheckboxField(_ *FieldDefinition, value any) (any, string) {
	switch typed := value.(type) {
	case bool:
		return typed, ""
	case string:
		switch strings.ToLower(strings.TrimSpace(typed)) {
		case "true", "on", "1":
			return true, ""
		case "false", "0", "":
			return false, ""
		default:
			return nil, "type"
		}
	default:
		return nil, "type"
	}
}
