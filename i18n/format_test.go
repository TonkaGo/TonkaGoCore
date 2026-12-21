package i18n

import "testing"

func TestFormat(t *testing.T) {
	text := "{a} {b} {a} {c} {missing} {{a}} {empty} {nil}"
	got := Format(text, map[string]any{"a": "$1{b}", "b": 0, "c": false, "empty": "", "nil": nil})
	if got != "$1{b} 0 $1{b} false {missing} {{a}}  {nil}" {
		t.Fatal(got)
	}
	if Format(text) != text {
		t.Fatal("literal text changed")
	}
}
