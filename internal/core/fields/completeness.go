package fields

import "strings"

// LanguageCompleteness tells how much of the counted fields one language
// has. Language is empty for a class without localized counted fields.
type LanguageCompleteness struct {
	Language string   `json:"language"`
	Filled   int      `json:"filled"`
	Total    int      `json:"total"`
	Percent  int      `json:"percent"`
	Missing  []string `json:"missing"`
	Invalid  []string `json:"invalid"`
}

// Completeness rates object data per language. Required fields and fields
// marked for completeness count; a value that breaks a field rule counts
// as unfilled. Fields without languages count in every language. The
// result is nil when the class counts no field.
func Completeness(definition ClassDefinition, data map[string]any, languages []string) []LanguageCompleteness {
	var counted []*FieldDefinition
	localized := false
	for i := range definition.Fields {
		field := &definition.Fields[i]
		if field.Required || field.Completeness {
			counted = append(counted, field)
			localized = localized || field.Localized
		}
	}
	if len(counted) == 0 {
		return nil
	}
	if !localized || len(languages) == 0 {
		languages = []string{""}
	}
	result := make([]LanguageCompleteness, 0, len(languages))
	for _, language := range languages {
		entry := LanguageCompleteness{Language: language, Total: len(counted), Missing: []string{}, Invalid: []string{}}
		for _, field := range counted {
			value := data[field.Name]
			if field.Localized {
				values, _ := value.(map[string]any)
				value = values[language]
			}
			text, isText := value.(string)
			switch {
			case value == nil || isEmptyValue(value) || (isText && strings.TrimSpace(text) == ""):
				entry.Missing = append(entry.Missing, field.Name)
			case field.ruleViolation(value) != "":
				entry.Invalid = append(entry.Invalid, field.Name)
			default:
				entry.Filled++
			}
		}
		// Rounded down: 100 only when nothing is missing.
		entry.Percent = entry.Filled * 100 / entry.Total
		result = append(result, entry)
	}
	return result
}
