package fields

import (
	"strings"
)

// FieldCountry is one country selected from the ISO 3166-1 alpha-2
// list, stored as the upper-case alpha-2 code (e.g. "CH").
const FieldCountry FieldType = "country"

// FieldCountries is a set of countries (list of alpha-2 codes).
const FieldCountries FieldType = "countries"

// validateCountryCode normalizes one code and reports whether it is a
// known ISO 3166-1 alpha-2 code. The error code follows the select
// convention ("option") so editors can show the same message.
func validateCountryCode(value any) (any, string) {
	text, ok := value.(string)
	if !ok {
		return nil, "type"
	}
	code := strings.ToUpper(strings.TrimSpace(text))
	if !IsCountryCode(code) {
		return nil, "option"
	}
	return code, ""
}

func validateCountryField(field *FieldDefinition, value any) (any, string) {
	return validateCountryCode(value)
}

func validateCountriesField(field *FieldDefinition, value any) (any, string) {
	var items []any
	switch typed := value.(type) {
	case string:
		items = []any{typed}
	case []any:
		items = typed
	default:
		return nil, "type"
	}
	normalized := make([]any, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		code, errCode := validateCountryCode(item)
		if errCode != "" {
			return nil, errCode
		}
		if !seen[code.(string)] {
			seen[code.(string)] = true
			normalized = append(normalized, code)
		}
	}
	return normalized, ""
}
