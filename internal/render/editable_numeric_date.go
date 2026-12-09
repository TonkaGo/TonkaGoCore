package render

import (
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"strconv"
	"strings"
	"time"
)

const numericEditableKind = "core/numeric"
const dateEditableKind = "core/date"

// Numeric renders a number or an edit-mode marker. A default is used only
// when no editable row exists; a stored null is deliberately kept empty.
func (v *DocumentView) Numeric(name string, options ...Options) (template.HTML, error) {
	if err := validateEditableOptions(options, "minValue", "maxValue", "width", "class", "defaultValue", "decimalPrecision", "required"); err != nil {
		return "", err
	}
	attrs, err := numericDateCommonAttrs(v, options)
	if err != nil {
		return "", err
	}
	var bounds [2]*float64
	for i, key := range []string{"minValue", "maxValue"} {
		if value := v.option(options, key); value != nil {
			n, err := numericOption(value)
			if err != nil {
				return "", fmt.Errorf("numeric %q: %s: %w", name, key, err)
			}
			bounds[i] = &n
			attrs += ` data-tonkago-` + []string{"min", "max"}[i] + `="` + strconv.FormatFloat(n, 'g', -1, 64) + `"`
		}
	}
	if bounds[0] != nil && bounds[1] != nil && *bounds[0] > *bounds[1] {
		return "", fmt.Errorf("numeric %q: minValue exceeds maxValue", name)
	}
	if value := v.option(options, "decimalPrecision"); value != nil {
		precision, err := numericOption(value)
		if err != nil || precision < 0 || precision > 12 || math.Trunc(precision) != precision {
			return "", fmt.Errorf("numeric %q: decimalPrecision must be an integer from 0 to 12", name)
		}
		attrs += ` data-tonkago-precision="` + strconv.FormatFloat(precision, 'f', 0, 64) + `"`
	}
	if value := v.option(options, "required"); value != nil {
		required, ok := value.(bool)
		if !ok {
			return "", fmt.Errorf("numeric %q: required must be boolean", name)
		}
		if required {
			attrs += ` data-tonkago-required="true"`
		}
	}
	var defaultValue *float64
	if value := v.option(options, "defaultValue"); value != nil {
		s, ok := value.(string)
		if !ok {
			return "", fmt.Errorf("numeric %q: defaultValue must be a string", name)
		}
		number, err := numericOption(s)
		if err != nil {
			return "", fmt.Errorf("numeric %q: defaultValue: %w", name, err)
		}
		defaultValue = &number
	}
	editable, exists := v.editables[name]
	value := ""
	if exists {
		if editable.Type != numericEditableKind {
			return "", fmt.Errorf("numeric %q: stored editable has type %q", name, editable.Type)
		}
		var data struct {
			Value *float64 `json:"value"`
		}
		if err := unmarshalNumericDateData(editable.Data, &data); err != nil {
			return "", fmt.Errorf("numeric %q: invalid stored value: %w", name, err)
		}
		if data.Value != nil {
			value = strconv.FormatFloat(*data.Value, 'g', -1, 64)
		}
	} else if defaultValue != nil {
		value = strconv.FormatFloat(*defaultValue, 'g', -1, 64)
		attrs += ` data-tonkago-default-applied="true"`
	}
	return v.numericDateMarker(name, numericEditableKind, value, attrs), nil
}

// Date stores a calendar date, not a timestamp. Supported output formats are
// YYYY-MM-DD and DD.MM.YYYY; other ReferenceCMS date formats are rejected.
func (v *DocumentView) Date(name string, options ...Options) (template.HTML, error) {
	if err := validateEditableOptions(options, "class", "format", "outputIsoFormat"); err != nil {
		return "", err
	}
	attrs, err := numericDateCommonAttrs(v, options)
	if err != nil {
		return "", err
	}
	if format := v.option(options, "format"); format != nil {
		s, ok := format.(string)
		if !ok || s != "Y-m-d" {
			return "", fmt.Errorf("date %q: only format Y-m-d is supported", name)
		}
	}
	outputFormat := "YYYY-MM-DD"
	if format := v.option(options, "outputIsoFormat"); format != nil {
		var ok bool
		outputFormat, ok = format.(string)
		if !ok || (outputFormat != "YYYY-MM-DD" && outputFormat != "DD.MM.YYYY") {
			return "", fmt.Errorf("date %q: unsupported outputIsoFormat", name)
		}
	}
	value := ""
	if editable, exists := v.editables[name]; exists {
		if editable.Type != dateEditableKind {
			return "", fmt.Errorf("date %q: stored editable has type %q", name, editable.Type)
		}
		var data struct {
			Value *string `json:"value"`
		}
		if err := unmarshalNumericDateData(editable.Data, &data); err != nil {
			return "", fmt.Errorf("date %q: invalid stored value: %w", name, err)
		}
		if data.Value != nil {
			value = *data.Value
			date, err := time.Parse("2006-01-02", value)
			if err != nil || len(value) != 10 || date.Year() == 0 || date.Format("2006-01-02") != value {
				return "", fmt.Errorf("date %q: invalid calendar date", name)
			}
		}
	}
	if v.editmode {
		return v.numericDateMarker(name, dateEditableKind, value, attrs), nil
	}
	if value != "" && outputFormat == "DD.MM.YYYY" {
		value = value[8:10] + "." + value[5:7] + "." + value[0:4]
	}
	return template.HTML(template.HTMLEscapeString(value)), nil
}

func unmarshalNumericDateData(raw []byte, target any) error {
	var inner string
	if json.Unmarshal(raw, &inner) == nil && json.Valid([]byte(inner)) {
		raw = []byte(inner)
	}
	return json.Unmarshal(raw, target)
}

func (v *DocumentView) numericDateMarker(name, kind, value, attrs string) template.HTML {
	if !v.editmode {
		return template.HTML(template.HTMLEscapeString(value))
	}
	return template.HTML(`<span data-tonkago-editable="` + template.HTMLEscapeString(name) +
		`" data-tonkago-type="` + kind + `" data-tonkago-value="` + template.HTMLEscapeString(value) +
		`"` + attrs + `></span>`)
}

func validateEditableOptions(options []Options, allowed ...string) error {
	allowedSet := make(map[string]bool, len(allowed))
	for _, key := range allowed {
		allowedSet[key] = true
	}
	for _, set := range options {
		for key := range set {
			if !allowedSet[key] {
				return fmt.Errorf("unsupported editable option %q", key)
			}
		}
	}
	return nil
}

func numericDateCommonAttrs(v *DocumentView, options []Options) (string, error) {
	attrs := ""
	if value := v.option(options, "class"); value != nil {
		class, ok := value.(string)
		if !ok {
			return "", fmt.Errorf("class must be a string")
		}
		attrs += ` class="` + template.HTMLEscapeString(class) + `"`
	}
	if value := v.option(options, "width"); value != nil {
		width, err := numericOption(value)
		if err != nil || width <= 0 || width > 10000 || math.Trunc(width) != width {
			return "", fmt.Errorf("width must be a positive integer no greater than 10000")
		}
		attrs += ` data-tonkago-width="` + strconv.FormatFloat(width, 'f', 0, 64) + `"`
	}
	return attrs, nil
}

func numericOption(value any) (float64, error) {
	s := fmt.Sprint(value)
	if strings.TrimSpace(s) != s || s == "" {
		return 0, fmt.Errorf("expected a finite number")
	}
	number, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, fmt.Errorf("expected a finite number")
	}
	return number, nil
}
