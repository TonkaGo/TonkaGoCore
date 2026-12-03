package fields

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// FieldNumber is an integer or decimal number field.
const FieldNumber FieldType = "number"

func validateNumberField(_ *FieldDefinition, value any) (any, string) {
	switch typed := value.(type) {
	case json.Number:
		return typed, ""
	case string:
		trimmed := strings.TrimSpace(typed)
		if parsed, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
			return parsed, ""
		}
		parsed, err := strconv.ParseFloat(trimmed, 64)
		if err != nil || math.IsInf(parsed, 0) || math.IsNaN(parsed) {
			return nil, "type"
		}
		return parsed, ""
	default:
		return nil, "type"
	}
}
