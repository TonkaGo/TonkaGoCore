package fields

import "strings"

// FieldLanguage is one CMS language code (e.g. "de" or "de_CH").
// The core accepts any lowercase code of 2-10 chars (same shape as
// language administration); existence in the language table is not
// required so classes can reference languages not yet created.
const FieldLanguage FieldType = "language"

// FieldLanguages is a set of language codes.
const FieldLanguages FieldType = "languages"

func validateLanguageCode(value any) (any, string) {
	text, ok := value.(string)
	if !ok {
		return nil, "type"
	}
	code := strings.ToLower(strings.TrimSpace(text))
	if len(code) < 2 || len(code) > 10 || code != strings.ToLower(code) {
		return nil, "type"
	}
	for _, r := range code {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return nil, "type"
		}
	}
	return code, ""
}

func validateLanguageField(_ *FieldDefinition, value any) (any, string) {
	return validateLanguageCode(value)
}

func validateLanguagesField(_ *FieldDefinition, value any) (any, string) {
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
		code, errCode := validateLanguageCode(item)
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
