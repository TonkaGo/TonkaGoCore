package form

import (
	"fmt"
	"math"
	"mime/multipart"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	defaultTextMax     = 500
	defaultTextareaMax = 10000
)

var (
	telPattern  = regexp.MustCompile(`^\+?[0-9 ()/.\-]{5,30}$`)
	linkPattern = regexp.MustCompile(`(?i)(https?://|www\.|\[url|<a\s)`)
)

// Input is one submission as the host received it.
type Input struct {
	Values url.Values
	Files  map[string][]*multipart.FileHeader
	Locale Locale
}

// Result is a validated submission.
type Result struct {
	// Values are typed: string, bool (checkbox), float64 (number),
	// []string (checkboxes), []File (uploads); empty optional fields
	// are left out.
	Values map[string]any
	Errors map[string]string
}

// Valid reports a submission without errors.
func (r Result) Valid() bool { return len(r.Errors) == 0 }

// Validate checks the submitted values and files against the
// definition. Unknown fields are ignored; repeated values for single
// fields are rejected (browsers never send them).
func (d *Definition) Validate(input Input) Result {
	values, locale := input.Values, d.Localize(input.Locale)
	result := Result{Values: map[string]any{}, Errors: map[string]string{}}
	fail := func(field *Field, code string, args ...string) {
		if _, exists := result.Errors[field.Name]; !exists {
			result.Errors[field.Name] = d.message(field, locale, code, args...)
		}
	}
	var texts []string
	for _, field := range d.fields {
		if field.Kind == KindFile {
			files, message := d.readFiles(field, input.Files[field.Name], locale)
			if message != "" {
				result.Errors[field.Name] = message
			} else if len(files) > 0 {
				result.Values[field.Name] = files
			}
			continue
		}
		raw := values[field.Name]
		if field.Kind != KindCheckboxes && len(raw) > 1 {
			fail(field, "invalid")
			continue
		}
		single := ""
		if len(raw) == 1 {
			single = raw[0]
		}
		switch field.Kind {
		case KindCheckbox:
			checked := single != ""
			if field.Required && !checked {
				fail(field, "required")
				continue
			}
			result.Values[field.Name] = checked
			continue
		case KindCheckboxes:
			if len(raw) > len(field.Choices) {
				fail(field, "invalid")
				continue
			}
			selected := make([]string, 0, len(raw))
			seen := map[string]bool{}
			for _, value := range raw {
				if !hasChoice(field.Choices, value) {
					fail(field, "choice")
					break
				}
				if !seen[value] {
					seen[value] = true
					selected = append(selected, value)
				}
			}
			if _, failed := result.Errors[field.Name]; failed {
				continue
			}
			if field.Required && len(selected) == 0 {
				fail(field, "required")
				continue
			}
			if len(selected) > 0 {
				result.Values[field.Name] = selected
			}
			continue
		}

		value := single
		if field.Kind == KindTextarea {
			value = strings.ReplaceAll(value, "\r\n", "\n")
		}
		value = strings.TrimSpace(value)
		if !utf8.ValidString(value) || hasControl(value, field.Kind == KindTextarea) {
			fail(field, "invalid")
			continue
		}
		if value == "" {
			if field.Required {
				fail(field, "required")
			}
			continue
		}
		length := utf8.RuneCountInString(value)
		maxLen := field.MaxLen
		if maxLen <= 0 {
			maxLen = defaultTextMax
			if field.Kind == KindTextarea {
				maxLen = defaultTextareaMax
			}
		}
		if length > maxLen {
			fail(field, "max_len", strconv.Itoa(maxLen))
			continue
		}
		if field.MinLen > 0 && length < field.MinLen {
			fail(field, "min_len", strconv.Itoa(field.MinLen))
			continue
		}
		var typed any = value
		if field.custom != nil {
			if len(field.Choices) > 0 && !hasChoice(field.Choices, value) {
				fail(field, "choice")
				continue
			}
			if field.custom.Validate != nil {
				converted, message := field.custom.Validate(value, field, locale)
				if message != "" {
					result.Errors[field.Name] = locale.T(message)
					continue
				}
				typed = converted
			}
			if number, ok := typed.(float64); ok && d.outOfRange(field, number, fail) {
				continue
			}
		}
		switch field.Kind {
		case KindEmail:
			address, err := mail.ParseAddress(value)
			if err != nil || address.Address != value || len(value) > 254 || !strings.Contains(value[strings.LastIndexByte(value, '@'):], ".") {
				fail(field, "email")
				continue
			}
		case KindURL:
			parsed, err := url.Parse(value)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
				fail(field, "url")
				continue
			}
		case KindTel:
			if !telPattern.MatchString(value) {
				fail(field, "tel")
				continue
			}
		case KindNumber:
			number, err := strconv.ParseFloat(strings.ReplaceAll(value, ",", "."), 64)
			if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
				fail(field, "number")
				continue
			}
			if d.outOfRange(field, number, fail) {
				continue
			}
			typed = number
		case KindTime, KindDateTimeLocal:
			layout := "15:04"
			if field.Kind == KindDateTimeLocal {
				layout = "2006-01-02T15:04"
			}
			parsed, err := time.Parse(layout, value)
			if err != nil || parsed.Format(layout) != value || (field.Kind == KindDateTimeLocal && parsed.Year() == 0) {
				fail(field, "invalid")
				continue
			}
		case KindDate:
			day, err := time.Parse("2006-01-02", value)
			if err != nil {
				fail(field, "date")
				continue
			}
			if limit, ok := dateLimit(field.MinDate); ok && day.Before(limit) {
				fail(field, "min_date", limit.Format("2006-01-02"))
				continue
			}
			if limit, ok := dateLimit(field.MaxDate); ok && day.After(limit) {
				fail(field, "max_date", limit.Format("2006-01-02"))
				continue
			}
		case KindSelect, KindRadio:
			if !hasChoice(field.Choices, value) {
				fail(field, "choice")
				continue
			}
		}
		if field.Pattern != nil && !field.Pattern.MatchString(value) {
			if field.PatternText != "" && field.messages["pattern"] == "" {
				result.Errors[field.Name] = locale.T(field.PatternText)
			} else {
				fail(field, "pattern")
			}
			continue
		}
		failed := false
		for _, check := range field.checks {
			if message := check(typed); message != "" {
				result.Errors[field.Name] = locale.T(message)
				failed = true
				break
			}
		}
		if failed {
			continue
		}
		if field.Kind == KindText || field.Kind == KindTextarea || (field.custom != nil && len(field.Choices) == 0) {
			texts = append(texts, value)
		}
		result.Values[field.Name] = typed
	}
	// Confirmation fields compare with their counterpart after both are
	// validated (an invalid counterpart already carries its own error).
	for _, field := range d.fields {
		if field.SameAs == "" {
			continue
		}
		if _, failed := result.Errors[field.Name]; failed {
			continue
		}
		if _, failed := result.Errors[field.SameAs]; failed {
			continue
		}
		if fmt.Sprint(result.Values[field.Name]) != fmt.Sprint(result.Values[field.SameAs]) {
			fail(field, "same_as")
		}
	}
	if len(result.Errors) == 0 && d.spam(texts) {
		result.Errors[FormError] = d.message(nil, locale, "spam")
	}
	return result
}

// outOfRange applies Min and Max to a number.
func (d *Definition) outOfRange(field *Field, number float64, fail func(*Field, string, ...string)) bool {
	switch {
	case field.Min != nil && number < *field.Min:
		fail(field, "min", formatNumber(*field.Min))
	case field.Max != nil && number > *field.Max:
		fail(field, "max", formatNumber(*field.Max))
	default:
		return false
	}
	return true
}

// spam applies the link limit and the blocklist to the text fields.
func (d *Definition) spam(texts []string) bool {
	links := 0
	for _, text := range texts {
		links += len(linkPattern.FindAllStringIndex(text, -1))
		lower := strings.ToLower(text)
		for _, word := range d.security.Blocklist {
			if strings.Contains(lower, word) {
				return true
			}
		}
	}
	return d.security.MaxLinks >= 0 && links > d.security.MaxLinks
}

func hasChoice(choices []Choice, value string) bool {
	for _, choice := range choices {
		if choice.Value == value {
			return true
		}
	}
	return false
}

func hasControl(value string, multiline bool) bool {
	for _, r := range value {
		if r == '\n' || r == '\t' {
			if !multiline && r == '\n' {
				return true
			}
			continue
		}
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return true
		}
	}
	return false
}

// dateLimit reads a MinDate/MaxDate value ("today" or YYYY-MM-DD).
func dateLimit(value string) (time.Time, bool) {
	switch value {
	case "":
		return time.Time{}, false
	case "today":
		now := time.Now()
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC), true
	}
	day, err := time.Parse("2006-01-02", value)
	return day, err == nil
}

func formatNumber(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// Submission is the state of one valid submission while it is
// processed; hooks read and change it.
type Submission struct {
	Form     string
	Language string
	Locale   Locale
	// Values are the typed values (see Result.Values).
	Values map[string]any
	// ObjectID and ObjectPath are set once the object is stored (or
	// the bound object for updates).
	ObjectID   int64
	ObjectPath string
	// SkipObject and SkipMails let a Before hook stop these steps.
	SkipObject bool
	SkipMails  bool
	// MailData adds placeholder values for all mails.
	MailData map[string]any
	// Flash and Redirect override the success answer.
	Flash    string
	Redirect string
	errors   map[string]string
}

// NewSubmission creates the processing state (host side).
func NewSubmission(form string, locale Locale, values map[string]any) *Submission {
	return &Submission{Form: form, Language: locale.Language, Locale: locale, Values: values, MailData: map[string]any{}, errors: map[string]string{}}
}

// Files returns the uploads of a file field.
func (s *Submission) Files(name string) []File {
	files, _ := s.Values[name].([]File)
	return files
}

// Fail records an error for a field (or FormError); processing stops
// after the hook and the form is shown again.
func (s *Submission) Fail(field, message string) {
	if _, exists := s.errors[field]; !exists {
		s.errors[field] = message
	}
}

// Errors returns the recorded errors.
func (s *Submission) Errors() map[string]string { return s.errors }

// String returns a value as text ("" when missing).
func (s *Submission) String(name string) string {
	switch value := s.Values[name].(type) {
	case string:
		return value
	case float64:
		return formatNumber(value)
	case []string:
		return strings.Join(value, ", ")
	case bool:
		if value {
			return "1"
		}
	case []File:
		names := make([]string, len(value))
		for i, file := range value {
			names[i] = file.Filename
		}
		return strings.Join(names, ", ")
	}
	return ""
}

// Bool returns a checkbox value.
func (s *Submission) Bool(name string) bool {
	value, _ := s.Values[name].(bool)
	return value
}
