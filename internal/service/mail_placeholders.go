package service

import (
	"fmt"
	"html/template"
	"regexp"
	"strings"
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
		if html {
			return strings.ReplaceAll(template.HTMLEscapeString(plain), "\n", "<br>")
		}
		return strings.NewReplacer("\r", " ", "\n", " ").Replace(plain)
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
