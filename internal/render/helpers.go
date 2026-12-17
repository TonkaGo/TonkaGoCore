package render

// Pure template helpers (global functions): numbers, text and regular
// expressions. They take the piped value last, so they chain:
//
//	{{ .Data.price | round 2 }}   {{ .Data.title | truncate 80 }}

import (
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// number converts template values (int, float, json.Number, numeric
// string) to float64; ok is false for everything else.
func number(value any) (float64, bool) {
	switch typed := value.(type) {
	case nil:
		return 0, false
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case uint:
		return float64(typed), true
	case uint64:
		return float64(typed), true
	case json.Number:
		f, err := typed.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(typed), ",", "."), 64)
		return f, err == nil
	}
	return 0, false
}

func numberOrZero(value any) float64 {
	f, _ := number(value)
	return f
}

func roundTo(decimals int, value float64) float64 {
	if decimals < 0 {
		decimals = 0
	}
	if decimals > 12 {
		decimals = 12
	}
	factor := math.Pow10(decimals)
	return math.Round(value*factor) / factor
}

var helperRegexCache = struct {
	sync.Mutex
	entries map[string]*regexp.Regexp
}{entries: map[string]*regexp.Regexp{}}

// helperRegex compiles a template-supplied expression (RE2, so no
// catastrophic backtracking); nil for an invalid or oversized one.
func helperRegex(pattern string) *regexp.Regexp {
	if len(pattern) > 500 {
		return nil
	}
	helperRegexCache.Lock()
	defer helperRegexCache.Unlock()
	if compiled, ok := helperRegexCache.entries[pattern]; ok {
		return compiled
	}
	compiled, err := regexp.Compile(pattern)
	if err != nil {
		compiled = nil
	}
	if len(helperRegexCache.entries) < 256 {
		helperRegexCache.entries[pattern] = compiled
	}
	return compiled
}

var slugStrip = regexp.MustCompile(`[^a-z0-9]+`)

var slugReplacer = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "é", "e", "è", "e", "ê", "e", "à", "a", "â", "a", "ç", "c", "î", "i", "ô", "o", "û", "u", "ñ", "n")

// helperFuncs are merged into the template functions.
func helperFuncs() template.FuncMap {
	return template.FuncMap{
		"round": func(decimals int, value any) float64 { return roundTo(decimals, numberOrZero(value)) },
		"floor": func(value any) float64 { return math.Floor(numberOrZero(value)) },
		"ceil":  func(value any) float64 { return math.Ceil(numberOrZero(value)) },
		"abs":   func(value any) float64 { return math.Abs(numberOrZero(value)) },
		"mul":   func(a, b any) float64 { return numberOrZero(a) * numberOrZero(b) },
		// div(divisor, value) = value / divisor, so it chains: {{ .total | div 4 }}.
		"div": func(divisor, value any) float64 {
			d := numberOrZero(divisor)
			if d == 0 {
				return 0
			}
			return numberOrZero(value) / d
		},
		"mod": func(divisor, value any) float64 {
			d := numberOrZero(divisor)
			if d == 0 {
				return 0
			}
			return math.Mod(numberOrZero(value), d)
		},
		"min": func(a, b any) float64 { return math.Min(numberOrZero(a), numberOrZero(b)) },
		"max": func(a, b any) float64 { return math.Max(numberOrZero(a), numberOrZero(b)) },
		// replace(old, new, text)
		"replace": func(old, replacement, text string) string { return strings.ReplaceAll(text, old, replacement) },
		"split":   func(separator, text string) []string { return strings.Split(text, separator) },
		"hasPrefix": func(prefix, text string) bool {
			return strings.HasPrefix(text, prefix)
		},
		"hasSuffix": func(suffix, text string) bool {
			return strings.HasSuffix(text, suffix)
		},
		// regexMatch(pattern, text): the expression finds a match anywhere
		// (anchor it with ^…$ for the whole text); invalid → false.
		"regexMatch": func(pattern, text string) bool {
			compiled := helperRegex(pattern)
			return compiled != nil && compiled.MatchString(text)
		},
		// regexReplace(pattern, replacement, text); $1 refers to groups.
		"regexReplace": func(pattern, replacement, text string) string {
			compiled := helperRegex(pattern)
			if compiled == nil {
				return text
			}
			return compiled.ReplaceAllString(text, replacement)
		},
		// regexFind(pattern, text): the first match ("" without one).
		"regexFind": func(pattern, text string) string {
			compiled := helperRegex(pattern)
			if compiled == nil {
				return ""
			}
			return compiled.FindString(text)
		},
		// truncate(length, text): cuts at a word boundary and appends "…".
		"truncate": func(length int, text string) string {
			runes := []rune(strings.TrimSpace(text))
			if length < 1 || len(runes) <= length {
				return string(runes)
			}
			cut := runes[:length]
			for i := len(cut) - 1; i > length/2; i-- {
				if unicode.IsSpace(cut[i]) {
					cut = cut[:i]
					break
				}
			}
			return strings.TrimRight(string(cut), " .,;:!?-") + "…"
		},
		"slugify": func(text string) string {
			slug := slugStrip.ReplaceAllString(slugReplacer.Replace(strings.ToLower(text)), "-")
			return strings.Trim(slug, "-")
		},
		// nl2br escapes the text and turns line breaks into <br>.
		"nl2br": func(text string) template.HTML {
			escaped := template.HTMLEscapeString(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"))
			return template.HTML(strings.ReplaceAll(escaped, "\n", "<br>"))
		},
	}
}

// separators returns the decimal and thousands separators of a language.
func separators(language string) (decimal, thousands string) {
	language = strings.ToLower(strings.ReplaceAll(language, "_", "-"))
	base, _, _ := strings.Cut(language, "-")
	switch {
	case language == "de-ch" || language == "fr-ch" || language == "it-ch":
		return ".", "’"
	case base == "fr":
		return ",", "\u202f"
	case base == "de" || base == "it" || base == "es" || base == "nl" || base == "pt" || base == "tr" || base == "da":
		return ",", "."
	case base == "pl" || base == "cs" || base == "sv" || base == "nb" || base == "fi" || base == "ru":
		return ",", "\u00a0"
	}
	return ".", ","
}

// formatNumber writes a number with the separators of the language and a
// fixed count of decimals (grouped thousands).
func formatNumber(language string, value float64, decimals int) string {
	if decimals < 0 {
		decimals = 0
	}
	if decimals > 12 {
		decimals = 12
	}
	decimal, thousands := separators(language)
	text := strconv.FormatFloat(math.Abs(roundTo(decimals, value)), 'f', decimals, 64)
	whole, fraction, _ := strings.Cut(text, ".")
	var grouped strings.Builder
	for index, digit := range whole {
		if index > 0 && (len(whole)-index)%3 == 0 {
			grouped.WriteString(thousands)
		}
		grouped.WriteRune(digit)
	}
	result := grouped.String()
	if fraction != "" {
		result += decimal + fraction
	}
	if value < 0 && strings.Trim(text, "0.") != "" {
		result = "−" + result
	}
	return result
}

// renderLanguage is the language of the render ("en" when unknown).
func (v *DocumentView) renderLanguage() string {
	if v.languageSupport != nil && v.languageSupport.Language != "" {
		return v.languageSupport.Language
	}
	return "en"
}

// Number formats a number in the render language:
// {{ .Doc.Number .Data.price 2 }} → 1.234,50 (de) / 1,234.50 (en).
func (v *DocumentView) Number(value any, decimals int) string {
	f, ok := number(value)
	if !ok {
		return ""
	}
	return formatNumber(v.renderLanguage(), f, decimals)
}

// Money formats an amount with a currency code:
// {{ .Doc.Money .Data.price "CHF" }} → 1.234,50 CHF (de) / CHF 1,234.50 (en).
func (v *DocumentView) Money(value any, currency string) string {
	f, ok := number(value)
	if !ok {
		return ""
	}
	amount := formatNumber(v.renderLanguage(), f, 2)
	if strings.HasPrefix(strings.ToLower(v.renderLanguage()), "en") {
		return currency + "\u00a0" + amount
	}
	return amount + "\u00a0" + currency
}

// Percent formats a ratio as percent: {{ .Doc.Percent 0.075 1 }} → 7,5 %.
func (v *DocumentView) Percent(value any, decimals int) string {
	f, ok := number(value)
	if !ok {
		return ""
	}
	return formatNumber(v.renderLanguage(), f*100, decimals) + "\u00a0%"
}

// QuantityUnit is one unit definition (Admin → Einheiten).
type QuantityUnit struct {
	ID           string
	Abbreviation string
	Name         string
	BaseUnit     string
	Factor       float64
	Offset       float64
}

// QuantityLookup finds a unit by id (nil when unknown).
type QuantityLookup func(id string) *QuantityUnit

// SetQuantityLookup wires the unit definitions for {{ .Doc.Quantity }}.
func (v *DocumentView) SetQuantityLookup(lookup QuantityLookup) { v.quantityLookup = lookup }

// Quantity formats a value with the abbreviation of its unit. Takes a
// quantityvalue field ({"value":…,"unit":"kg"}) or value and unit id:
//
//	{{ .Doc.Quantity .Data.weight }}            → 1,5 kg
//	{{ .Doc.Quantity .Data.weight "g" }}        → 1.500 g   (converted)
//	{{ .Doc.Quantity 2.5 "kg" 1 }}              → 2,5 kg    (value, unit, decimals)
//
// A unit that is not defined is printed as given.
func (v *DocumentView) Quantity(args ...any) string {
	var amount float64
	var unitID string
	rest := args
	if len(args) > 0 {
		if field, ok := args[0].(map[string]any); ok {
			amount, _ = number(field["value"])
			unitID = fmt.Sprint(field["unit"])
			rest = args[1:]
		} else if len(args) > 1 {
			amount, _ = number(args[0])
			unitID = fmt.Sprint(args[1])
			rest = args[2:]
		}
	}
	if unitID == "" || unitID == "<nil>" {
		return ""
	}
	target, decimals := unitID, -1
	for _, extra := range rest {
		switch typed := extra.(type) {
		case string:
			target = typed
		default:
			if n, ok := number(typed); ok {
				decimals = int(n)
			}
		}
	}
	from, to := v.unit(unitID), v.unit(target)
	label := unitID
	if from != nil {
		label = firstNonEmpty(from.Abbreviation, from.ID)
	}
	if target != unitID && from != nil && to != nil && from.BaseUnit == to.BaseUnit && to.Factor != 0 {
		amount = ((amount*from.Factor + from.Offset) - to.Offset) / to.Factor
		label = firstNonEmpty(to.Abbreviation, to.ID)
	}
	if decimals < 0 {
		decimals = 0
		if amount != math.Trunc(amount) {
			decimals = 2
			if roundTo(1, amount) == amount {
				decimals = 1
			}
		}
	}
	return formatNumber(v.renderLanguage(), amount, decimals) + "\u00a0" + label
}

func (v *DocumentView) unit(id string) *QuantityUnit {
	if v.quantityLookup == nil || id == "" {
		return nil
	}
	return v.quantityLookup(id)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
