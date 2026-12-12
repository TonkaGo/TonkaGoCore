package fields

// FieldQuantityValue is a measured value with a unit, stored as
// {"value":<number>,"unit":"kg"} (ReferenceCMS QuantityValue shape).
// The unit is free text (max 50 chars); the value must be numeric.
const FieldQuantityValue FieldType = "quantityvalue"

func validateQuantityValueField(_ *FieldDefinition, value any) (any, string) {
	qv, ok := value.(map[string]any)
	if !ok || len(qv) != 2 {
		return nil, "type"
	}
	unit, okUnit := qv["unit"].(string)
	if !okUnit || len(unit) > 50 {
		return nil, "type"
	}
	number, code := validateNumberField(nil, qv["value"])
	if code != "" {
		return nil, code
	}
	return map[string]any{"value": number, "unit": unit}, ""
}
