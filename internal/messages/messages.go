// Package messages translates the texts that the server writes itself:
// error messages, job names and the labels of permissions, settings and
// field types. The code holds the English text; messages.json holds the
// other Studio languages under that text as key.
package messages

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// languages are the languages of the catalog columns, in their order.
// English is the text in the code.
var languages = [4]string{"de", "fr", "it", "es"}

//go:embed messages.json
var catalogJSON []byte

// catalog maps an English text to its translations. A broken file is
// caught by the package tests; at run time the texts stay English.
var catalog = sync.OnceValue(func() map[string][4]string {
	rows := map[string][4]string{}
	if err := json.Unmarshal(catalogJSON, &rows); err != nil {
		return nil
	}
	return rows
})

const (
	// Longer texts are never catalog messages; they stay as they are.
	maxText  = 2000
	maxDepth = 3
)

// Known reports whether the catalog has translations for a text of the
// code. For a text with values it expects the format string.
func Known(text string) bool {
	_, ok := catalog()[text]
	return ok
}

// Match returns the Studio language for a user language or an
// Accept-Language header, or "en" when none fits.
func Match(accept string) string {
	for part := range strings.SplitSeq(accept, ",") {
		tag, _, _ := strings.Cut(part, ";")
		base, _, _ := strings.Cut(strings.ReplaceAll(strings.ToLower(strings.TrimSpace(tag)), "_", "-"), "-")
		if base == "en" || slices.Contains(languages[:], base) {
			return base
		}
	}
	return "en"
}

// Localize returns an English server text in the given language. The
// text may already contain its values ("CSV line 12 is unreadable."):
// it is matched against the format strings of the catalog ("CSV line %d
// is unreadable."). Unknown texts and languages return it unchanged.
func Localize(language, text string) string {
	column := slices.Index(languages[:], Match(language))
	if column < 0 || len(text) > maxText {
		return text
	}
	return localize(column, text, 0)
}

func localize(column int, text string, depth int) string {
	if text == "" || depth > maxDepth {
		return text
	}
	if row, ok := catalog()[text]; ok {
		return row[column]
	}
	for _, pattern := range patterns() {
		values := pattern.match.FindStringSubmatch(text)
		if values == nil {
			continue
		}
		args := make([]any, len(values)-1)
		for i, value := range values[1:] {
			args[i] = value
			// Quoted values are names and input; only a nested message
			// is a text of the server.
			if pattern.verbs[i] == "%v" || pattern.verbs[i] == "%s" {
				args[i] = localize(column, value, depth+1)
			}
		}
		return fmt.Sprintf(verb.ReplaceAllString(catalog()[pattern.key][column], "%s"), args...)
	}
	return text
}

// verb matches the format verbs used in the catalog. Translations keep
// the verbs of the English text in the same order (see the tests).
var verb = regexp.MustCompile(`%[dsqvw]`)

type pattern struct {
	key     string
	verbs   []string
	literal int
	match   *regexp.Regexp
}

// patterns are the catalog texts with values, most specific first.
var patterns = sync.OnceValue(func() []pattern {
	var out []pattern
	for key := range catalog() {
		verbs := verb.FindAllString(key, -1)
		literals := verb.Split(key, -1)
		literal := len(strings.Trim(strings.Join(literals, ""), " :.()"))
		if len(verbs) == 0 || literal == 0 {
			continue
		}
		var expr strings.Builder
		expr.WriteString(`(?s)^`)
		for i, part := range literals {
			expr.WriteString(regexp.QuoteMeta(strings.ReplaceAll(part, "%%", "%")))
			if i == len(verbs) {
				break
			}
			switch verbs[i] {
			case "%d":
				expr.WriteString(`(-?\d+)`)
			case "%q":
				expr.WriteString(`(".*?")`)
			default:
				expr.WriteString(`(.*?)`)
			}
		}
		expr.WriteString(`$`)
		out = append(out, pattern{key: key, verbs: verbs, literal: literal, match: regexp.MustCompile(expr.String())})
	}
	slices.SortFunc(out, func(a, b pattern) int {
		if a.literal != b.literal {
			return b.literal - a.literal
		}
		return strings.Compare(a.key, b.key)
	})
	return out
})
