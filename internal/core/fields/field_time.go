package fields

import "time"

const FieldTime FieldType = "time"

func validateTimeField(_ *FieldDefinition, value any) (any, string) {
	text, ok := value.(string)
	if !ok {
		return nil, "type"
	}
	for _, layout := range []string{"15:04", "15:04:05"} {
		if _, err := time.Parse(layout, text); err == nil {
			return text, ""
		}
	}
	return nil, "type"
}
