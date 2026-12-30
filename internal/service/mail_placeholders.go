package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"regexp"
	"slices"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// placeholderPattern matches {{ name }} in e-mail subjects and texts
// written in the studio (letters, digits, _ . -).
var placeholderPattern = regexp.MustCompile(`\{\{\s*([A-Za-z][A-Za-z0-9_.-]{0,63})\s*\}\}`)

// ApplyPlaceholders fills {{ name }} with the send data in one pass
// (inserted values are never scanned again). Without data the text
// stays unchanged (studio test sends show the placeholders). HTML
// output escapes the values; template.HTML values (all_fields) are
// trusted markup built by the core. Plain output (subject) removes
// line breaks. Unknown names become empty. Dotted names walk nested
// maps ({{ Object.vorname }} in newsletters); maps and lists of maps
// themselves are never printed.
func ApplyPlaceholders(text string, data map[string]any, html bool) string {
	if html {
		return fillPlaceholders(text, data, true, func(plain string) string {
			return strings.ReplaceAll(template.HTMLEscapeString(plain), "\n", "<br>")
		})
	}
	return fillPlaceholders(text, data, false, strings.NewReplacer("\r", " ", "\n", " ").Replace)
}

// fillEditables fills the placeholders in the text fields of an e-mail
// template, which reads them with .Doc.Editable. Rich text gets escaped
// values, plain fields are escaped by the template.
func fillEditables(editables []core.DocumentEditable, data map[string]any) ([]core.DocumentEditable, error) {
	filled := slices.Clone(editables)
	for i, editable := range filled {
		if !slices.Contains([]string{"input", "textarea", "wysiwyg"}, editable.Type) || !bytes.Contains(editable.Data, []byte("{{")) {
			continue
		}
		var payload map[string]any
		if err := decodeLoose(editable.Data, &payload); err != nil {
			return nil, fmt.Errorf("decode email editable %s: %w", editable.Name, err)
		}
		text, ok := payload["text"].(string)
		if !ok {
			continue
		}
		if editable.Type == "textarea" {
			// The template keeps the line breaks of a textarea.
			payload["text"] = fillPlaceholders(text, data, false, func(plain string) string { return plain })
		} else {
			payload["text"] = ApplyPlaceholders(text, data, editable.Type == "wysiwyg")
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("encode email editable %s: %w", editable.Name, err)
		}
		filled[i].Data = encoded
	}
	return filled, nil
}

func fillPlaceholders(text string, data map[string]any, html bool, write func(plain string) string) string {
	if len(data) == 0 || !strings.Contains(text, "{{") {
		return text
	}
	return placeholderPattern.ReplaceAllStringFunc(text, func(match string) string {
		name := placeholderPattern.FindStringSubmatch(match)[1]
		value, ok := lookupPlaceholder(data, name)
		if !ok || value == nil {
			return ""
		}
		if trusted, isHTML := value.(template.HTML); isHTML {
			if html {
				return string(trusted)
			}
			return ""
		}
		var plain string
		switch typed := value.(type) {
		case string:
			plain = typed
		case []string:
			plain = strings.Join(typed, ", ")
		case map[string]any, []any, []map[string]any:
			return ""
		default:
			plain = fmt.Sprint(typed)
		}
		return write(plain)
	})
}

// lookupPlaceholder resolves a placeholder name: the exact key first,
// then a dotted path through nested maps.
func lookupPlaceholder(data map[string]any, name string) (any, bool) {
	if value, ok := data[name]; ok {
		return value, true
	}
	if !strings.Contains(name, ".") {
		return nil, false
	}
	var current any = data
	for _, part := range strings.Split(name, ".") {
		object, ok := current.(map[string]any)
		if !ok || part == "" {
			return nil, false
		}
		if current, ok = object[part]; !ok {
			return nil, false
		}
	}
	return current, true
}
