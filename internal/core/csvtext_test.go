package core

import (
	"strings"
	"testing"
	"time"
)

func TestCSVTextStopsFormulas(t *testing.T) {
	for text, want := range map[string]string{
		"":                             "",
		"Jacke":                        "Jacke",
		"a = b; c - d":                 "a = b; c - d",
		"=1+1":                         "'=1+1",
		"-5":                           "'-5",
		" =1+1":                        "' =1+1",
		"\t=1":                         "'\t'=1",
		"\r":                           "'\r",
		"'=1":                          "''=1",
		"'s Hertogenbosch":             "'s Hertogenbosch",
		"x;=cmd|'/C calc'!A0;":         "x;'=cmd|'/C calc'!A0;",
		"x; @SUM(1)":                   "x;' @SUM(1)",
		"x\n+cmd|'/C calc'!A0":         "x\n'+cmd|'/C calc'!A0",
		"x;-1+HYPERLINK(\"http://a\")": "x;'-1+HYPERLINK(\"http://a\")",
		"Set:\n- Jacke\n- Masse (cm)":  "Set:\n- Jacke\n- Masse (cm)",
		`x;"=1+1;y`:                    `x;'"=1+1;y`,
		"x,=1+1":                       "x,'=1+1",
		`x;+'\\h\[a.xlsx]S'!A1`:        `x;'+'\\h\[a.xlsx]S'!A1`,
		"Kontakt:\n@firma, -20%!":      "Kontakt:\n@firma, -20%!",
		"kalt&nbsp;-5 Grad":            "kalt&nbsp;-5 Grad",
	} {
		got := CSVText(text)
		if got != want {
			t.Errorf("CSVText(%q) = %q, want %q", text, got, want)
		}
		if back := CSVValue(got); back != text {
			t.Errorf("CSVValue(%q) = %q, want %q", got, back, text)
		}
	}
	start := time.Now()
	CSVValue(CSVText(strings.Repeat(";=", 1<<20)))
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("a long text takes %v", took)
	}
}

func FuzzCSVText(f *testing.F) {
	f.Add("x;=1")
	f.Add("''\t;'-a(")
	f.Fuzz(func(t *testing.T, text string) {
		if back := CSVValue(CSVText(text)); back != text {
			t.Errorf("%q came back as %q", text, back)
		}
	})
}
