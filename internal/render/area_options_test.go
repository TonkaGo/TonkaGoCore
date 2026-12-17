package render

import "testing"

func TestParseAreaOptions(t *testing.T) {
	options := parseAreaOptions([]Options{{"allowed": []any{"button", "image", "button"}, "limit": 2, "label": "Seitenleiste"}})
	if !options.accepts("button") || !options.accepts("image") || options.accepts("gallery") {
		t.Fatalf("allowed list wrong: %+v", options)
	}
	if len(options.order) != 2 || options.limit != 2 || options.label != "Seitenleiste" {
		t.Fatalf("options wrong: %+v", options)
	}
	if open := parseAreaOptions(nil); !open.accepts("anything") || open.limit != 0 {
		t.Fatal("an area without options accepts every brick")
	}
	if fromString := parseAreaOptions([]Options{{"allowed": "a, b", "max": "1"}}); !fromString.accepts("b") || fromString.limit != 1 {
		t.Fatalf("string options wrong: %+v", fromString)
	}
}
