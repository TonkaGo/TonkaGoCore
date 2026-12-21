// Package i18n formats translated text without looking up or storing keys.
package i18n

import (
	"fmt"
	"regexp"
	"strings"
)

var token = regexp.MustCompile(`\{\{?\w+\}\}?`)

// Format substitutes named {values} in a single pass. Earlier dictionaries
// win. Missing values and double-braced mail tokens stay visible.
func Format(text string, values ...map[string]any) string {
	if len(values) == 0 || !strings.Contains(text, "{") {
		return text
	}
	return token.ReplaceAllStringFunc(text, func(match string) string {
		if match[1] == '{' || match[len(match)-2] == '}' {
			return match
		}
		key := match[1 : len(match)-1]
		for _, params := range values {
			if value, ok := params[key]; ok && value != nil {
				return fmt.Sprint(value)
			}
		}
		return match
	})
}
