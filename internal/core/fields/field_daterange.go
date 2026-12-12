package fields

// FieldDateRange is a range of two calendar dates stored as
// {"from":"2026-01-01","to":"2026-01-31"} (from <= to).
const FieldDateRange FieldType = "daterange"

func validateDateRangeField(_ *FieldDefinition, value any) (any, string) {
	rangeMap, ok := value.(map[string]any)
	if !ok || len(rangeMap) != 2 {
		return nil, "type"
	}
	from, okFrom := rangeMap["from"].(string)
	to, okTo := rangeMap["to"].(string)
	if !okFrom || !okTo || !isISODate(from) || !isISODate(to) {
		return nil, "type"
	}
	if from > to {
		return nil, "option"
	}
	return map[string]any{"from": from, "to": to}, ""
}
