package render

import (
	"context"
	"html/template"
	"strings"
	"testing"
)

func runTemplate(t *testing.T, source string, data any) string {
	t.Helper()
	parsed, err := template.New("t").Funcs(templateFuncs()).Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := parsed.Execute(&out, data); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestPureHelpers(t *testing.T) {
	cases := map[string]string{
		`{{ 3.14159 | round 2 }}`:                              "3.14",
		`{{ "7" | div 2 }}`:                                    "3.5",
		`{{ mul 3 4 }}`:                                        "12",
		`{{ floor 2.9 }}-{{ ceil 2.1 }}-{{ abs -4 }}`:          "2-3-4",
		`{{ max 3 9 }}-{{ min 3 9 }}`:                          "9-3",
		`{{ "Größe & Übung" | slugify }}`:                      "groesse-uebung",
		`{{ "Hallo Welt wie geht es" | truncate 12 }}`:         "Hallo Welt…",
		`{{ regexMatch "^[A-Z]{2}[0-9]+$" "AB123" }}`:          "true",
		`{{ regexMatch "([" "x" }}`:                            "false",
		`{{ regexReplace "[0-9]+" "#" "a1b22" }}`:              "a#b#",
		`{{ regexFind "[0-9]+" "ab123c" }}`:                    "123",
		`{{ replace "-" "_" "a-b-c" }}`:                        "a_b_c",
		`{{ index (split "," "x,y,z") 1 }}`:                    "y",
		`{{ hasPrefix "ab" "abc" }}{{ hasSuffix "bc" "abc" }}`: "truetrue",
		`{{ "a<b\nc" | nl2br }}`:                               "a&lt;b<br>c",
		`{{ div 0 5 }}`:                                        "0",
	}
	for source, want := range cases {
		if got := runTemplate(t, source, nil); got != want {
			t.Errorf("%s = %q, want %q", source, got, want)
		}
	}
}

func TestLocalizedFormats(t *testing.T) {
	view := func(language string) *DocumentView {
		v := NewDocumentView(context.Background(), nil, nil, nil, nil, false, nil)
		v.SetLanguageSupport(LanguageSupport{Language: language})
		return v
	}
	if got := view("de").Number(1234567.891, 2); got != "1.234.567,89" {
		t.Errorf("de number %q", got)
	}
	if got := view("en").Number(1234.5, 2); got != "1,234.50" {
		t.Errorf("en number %q", got)
	}
	if got := view("de-CH").Number(1234.5, 2); got != "1’234.50" {
		t.Errorf("ch number %q", got)
	}
	if got := view("de").Number(-1234.5, 0); got != "−1.235" {
		t.Errorf("negative %q", got)
	}
	if got := view("de").Money(1234.5, "CHF"); got != "1.234,50\u00a0CHF" {
		t.Errorf("de money %q", got)
	}
	if got := view("en").Money(9.5, "USD"); got != "USD\u00a09.50" {
		t.Errorf("en money %q", got)
	}
	if got := view("de").Percent(0.075, 1); got != "7,5\u00a0%" {
		t.Errorf("percent %q", got)
	}
	if view("de").Number("abc", 2) != "" {
		t.Error("non-number formatted")
	}
}

func TestQuantityFormatsAndConverts(t *testing.T) {
	v := NewDocumentView(context.Background(), nil, nil, nil, nil, false, nil)
	v.SetLanguageSupport(LanguageSupport{Language: "de"})
	units := map[string]*QuantityUnit{
		"kg": {ID: "kg", Abbreviation: "kg", BaseUnit: "kg", Factor: 1},
		"g":  {ID: "g", Abbreviation: "g", BaseUnit: "kg", Factor: 0.001},
	}
	v.SetQuantityLookup(func(id string) *QuantityUnit { return units[id] })
	if got := v.Quantity(map[string]any{"value": 1.5, "unit": "kg"}); got != "1,5\u00a0kg" {
		t.Errorf("field: %q", got)
	}
	if got := v.Quantity(map[string]any{"value": 1.5, "unit": "kg"}, "g"); got != "1.500\u00a0g" {
		t.Errorf("converted: %q", got)
	}
	if got := v.Quantity(2.5, "kg", 2); got != "2,50\u00a0kg" {
		t.Errorf("decimals: %q", got)
	}
	if got := v.Quantity(3, "stk"); got != "3\u00a0stk" {
		t.Errorf("unknown unit: %q", got)
	}
}
