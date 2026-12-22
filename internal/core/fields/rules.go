package fields

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Field rules limit the value of a field: a range for numbers, a length
// and a pattern for texts. Like required fields they are a publish gate,
// so a new rule never blocks saving an existing draft.

const (
	maxRuleLength    = 100000
	maxPatternLength = 200
)

// parseRules reads the rule options of a field definition.
func parseRules(object map[string]any, context string, field *FieldDefinition) error {
	for _, rule := range []struct {
		name   string
		target **float64
	}{{"min", &field.Min}, {"max", &field.Max}} {
		value, present := object[rule.name]
		if !present || value == nil {
			continue
		}
		number, ok := ruleNumber(value)
		if !ok {
			return invalidProperty(context+"."+rule.name, "must be a number")
		}
		if field.FieldType != FieldNumber {
			return invalidProperty(context+"."+rule.name, "only number fields can limit their value")
		}
		*rule.target = &number
	}
	if field.Min != nil && field.Max != nil && *field.Min > *field.Max {
		return invalidProperty(context+".max", "must not be less than the minimum")
	}

	isText := field.FieldType == FieldInput || field.FieldType == FieldTextarea
	for _, rule := range []struct {
		name   string
		target *int
	}{{"min_length", &field.MinLength}, {"max_length", &field.MaxLength}} {
		value, present := object[rule.name]
		if !present || value == nil {
			continue
		}
		number, ok := ruleNumber(value)
		if !ok || number != math.Trunc(number) || number < 0 || number > maxRuleLength {
			return invalidProperty(context+"."+rule.name, fmt.Sprintf("must be an integer from 0 to %d", maxRuleLength))
		}
		if number > 0 && !isText {
			return invalidProperty(context+"."+rule.name, "only input/textarea fields can limit their text")
		}
		*rule.target = int(number)
	}
	if field.MaxLength > 0 && field.MinLength > field.MaxLength {
		return invalidProperty(context+".max_length", "must not be less than the minimum")
	}

	if value, present := object["pattern"]; present && value != nil {
		text, ok := value.(string)
		if !ok {
			return invalidProperty(context+".pattern", "must be a string")
		}
		text = strings.TrimSpace(text)
		if text != "" {
			if !isText {
				return invalidProperty(context+".pattern", "only input/textarea fields can limit their text")
			}
			compiled, err := compilePattern(text)
			if err != nil {
				return invalidProperty(context+".pattern", "is not a valid pattern")
			}
			field.Pattern, field.compiled = text, compiled
		}
	}

	if value, present := object["completeness"]; present {
		counted, err := parseBool(value, context, "completeness")
		if err != nil {
			return err
		}
		field.Completeness = counted
	}
	return nil
}

// compilePattern anchors the pattern to the whole value. Go regular
// expressions run in linear time, so no pattern can stall the server.
func compilePattern(pattern string) (*regexp.Regexp, error) {
	if len(pattern) > maxPatternLength {
		return nil, fmt.Errorf("pattern is too long")
	}
	// Compile the bare pattern first: "a)(b" must not become valid.
	if _, err := regexp.Compile(pattern); err != nil {
		return nil, err
	}
	return regexp.Compile(`^(?:` + pattern + `)$`)
}

func ruleNumber(value any) (float64, bool) {
	var number float64
	switch typed := value.(type) {
	case json.Number:
		parsed, err := typed.Float64()
		if err != nil {
			return 0, false
		}
		number = parsed
	case float64:
		number = typed
	case int64:
		number = float64(typed)
	case int:
		number = float64(typed)
	default:
		return 0, false
	}
	return number, !math.IsInf(number, 0) && !math.IsNaN(number)
}

// ruleViolation returns the error code of the first broken rule. Empty
// values break no rule; required fields cover them.
func (f *FieldDefinition) ruleViolation(value any) string {
	if text, ok := value.(string); ok {
		if text == "" {
			return ""
		}
		length := utf8.RuneCountInString(text)
		if f.MinLength > 0 && length < f.MinLength {
			return "min_length"
		}
		if f.MaxLength > 0 && length > f.MaxLength {
			return "max_length"
		}
		if f.Pattern == "" {
			return ""
		}
		compiled := f.compiled
		if compiled == nil {
			var err error
			if compiled, err = compilePattern(f.Pattern); err != nil {
				return "pattern"
			}
		}
		if !compiled.MatchString(text) {
			return "pattern"
		}
		return ""
	}
	if f.Min == nil && f.Max == nil {
		return ""
	}
	number, ok := ruleNumber(value)
	switch {
	case !ok:
		return ""
	case f.Min != nil && number < *f.Min:
		return "min"
	case f.Max != nil && number > *f.Max:
		return "max"
	}
	return ""
}
