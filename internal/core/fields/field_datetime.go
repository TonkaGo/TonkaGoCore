package fields

import "time"

const FieldDateTime FieldType = "datetime"

func validateDateTimeField(_ *FieldDefinition, value any) (any, string) {
	text, ok := value.(string)
	if !ok {
		return nil, "type"
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05"} {
		if _, err := time.Parse(layout, text); err == nil {
			return text, ""
		}
	}
	return nil, "type"
}
