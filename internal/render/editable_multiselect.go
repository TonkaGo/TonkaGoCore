package render

import (
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"reflect"
	"strconv"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
)

const multiselectType = "core/multiselect"

// MultiselectValues returns the selected values in stored order, including an
// explicitly empty selection. An unset editable returns an empty slice.
func (v *DocumentView) MultiselectValues(name string) ([]string, error) {
	editable, exists := v.editables[name]
	if !exists {
		return []string{}, nil
	}
	if editable.Type != multiselectType {
		return nil, fmt.Errorf("%w: Multiselect %q hat einen anderen Editable-Typ", core.ErrInvalid, name)
	}
	data := decodeEditableJSON(editable.Data)
	items, ok := data["values"].([]any)
	if !ok {
		return nil, fmt.Errorf("%w: Multiselect %q benötigt ein Array von Zeichenketten", core.ErrInvalid, name)
	}
	values := make([]string, 0, len(items))
	for _, item := range items {
		value, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%w: Multiselect %q benötigt ein Array von Zeichenketten", core.ErrInvalid, name)
		}
		values = append(values, value)
	}
	return values, nil
}

type multiselectOption struct{ value, label string }

func multiselectSlice(value any) (reflect.Value, bool) {
	if value == nil {
		return reflect.Value{}, false
	}
	slice := reflect.ValueOf(value)
	return slice, slice.Kind() == reflect.Slice || slice.Kind() == reflect.Array
}

func multiselectStore(value any) ([]multiselectOption, error) {
	if value == nil {
		return nil, nil
	}
	store, ok := multiselectSlice(value)
	if !ok {
		return nil, fmt.Errorf("store must be an array of [value, label] pairs")
	}
	options := make([]multiselectOption, 0, store.Len())
	seen := make(map[string]bool)
	for i := 0; i < store.Len(); i++ {
		pair, valid := multiselectSlice(store.Index(i).Interface())
		if !valid || pair.Len() != 2 {
			return nil, fmt.Errorf("store item %d must be a [value, label] pair", i)
		}
		key, keyOK := pair.Index(0).Interface().(string)
		label, labelOK := pair.Index(1).Interface().(string)
		if !keyOK || !labelOK || seen[key] {
			return nil, fmt.Errorf("store item %d must have a unique string value and string label", i)
		}
		seen[key] = true
		options = append(options, multiselectOption{key, label})
	}
	return options, nil
}

func multiselectDimension(value any) (string, error) {
	n := reflect.ValueOf(value)
	if !n.IsValid() {
		return "", nil
	}
	var number float64
	switch n.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		number = float64(n.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		number = float64(n.Uint())
	case reflect.Float32, reflect.Float64:
		number = n.Float()
	default:
		return "", fmt.Errorf("dimension must be a positive integer")
	}
	if number <= 0 || number > 100000 || math.Trunc(number) != number {
		return "", fmt.Errorf("dimension must be a positive integer no greater than 100000")
	}
	return strconv.FormatFloat(number, 'f', 0, 64), nil
}

func multiselectEscape(value string) string {
	return strings.NewReplacer("\n", "&#10;", "\r", "&#13;", "\t", "&#9;").Replace(template.HTMLEscapeString(value))
}

// Multiselect renders the ReferenceCMS-style editor only in edit mode. Frontend
// templates read the ordered values using MultiselectValues.
// Supported options: store, width, height and class.
func (v *DocumentView) Multiselect(name string, options ...Options) (template.HTML, error) {
	values, err := v.MultiselectValues(name)
	if err != nil {
		return "", err
	}
	if !v.editmode {
		return "", nil
	}
	store, err := multiselectStore(v.option(options, "store"))
	if err != nil {
		return "", fmt.Errorf("%w: Multiselect %q: %v", core.ErrInvalid, name, err)
	}
	width, err := multiselectDimension(v.option(options, "width"))
	if err != nil {
		return "", fmt.Errorf("%w: Multiselect %q width: %v", core.ErrInvalid, name, err)
	}
	height, err := multiselectDimension(v.option(options, "height"))
	if err != nil {
		return "", fmt.Errorf("%w: Multiselect %q height: %v", core.ErrInvalid, name, err)
	}
	class := ""
	if raw := v.option(options, "class"); raw != nil {
		var ok bool
		class, ok = raw.(string)
		if !ok {
			return "", fmt.Errorf("%w: Multiselect %q class must be a string", core.ErrInvalid, name)
		}
	}
	selected := make(map[string]bool, len(values))
	for _, value := range values {
		selected[value] = true
	}
	known := make(map[string]bool, len(store))
	for _, option := range store {
		known[option.value] = true
	}
	// Retain values whose template option was removed instead of dropping them.
	for _, value := range values {
		if !known[value] {
			store = append(store, multiselectOption{value, value})
			known[value] = true
		}
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return "", fmt.Errorf("encode multiselect %q: %w", name, err)
	}
	var b strings.Builder
	b.WriteString(`<span class="` + multiselectEscape(class) + `"><select multiple aria-label="` + multiselectEscape(name) + `" data-tonkago-editable="` + multiselectEscape(name) + `" data-tonkago-type="` + multiselectType + `" data-tonkago-values="` + multiselectEscape(string(encoded)) + `"`)
	if width != "" || height != "" {
		b.WriteString(` style="`)
		if width != "" {
			b.WriteString("width:" + width + "px;")
		}
		if height != "" {
			b.WriteString("height:" + height + "px;")
		}
		b.WriteString(`"`)
	}
	b.WriteString(`>`)
	for _, option := range store {
		b.WriteString(`<option value="` + multiselectEscape(option.value) + `"`)
		if selected[option.value] {
			b.WriteString(` selected`)
		}
		b.WriteString(`>` + template.HTMLEscapeString(option.label) + `</option>`)
	}
	b.WriteString(`</select></span>`)
	return template.HTML(b.String()), nil
}
