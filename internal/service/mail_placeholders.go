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
// line breaks. Unknown names become empty.
func ApplyPlaceholders(text string, data map[string]any, html bool) string {
	if len(data) == 0 || !strings.Contains(text, "{{") {
		return text
	}
	return placeholderPattern.ReplaceAllStringFunc(text, func(match string) string {
		name := placeholderPattern.FindStringSubmatch(match)[1]
		value, ok := data[name]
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
		default:
			plain = fmt.Sprint(typed)
		}
		if html {
			return strings.ReplaceAll(template.HTMLEscapeString(plain), "\n", "<br>")
		}
		return strings.NewReplacer("\r", " ", "\n", " ").Replace(plain)
	})
}
