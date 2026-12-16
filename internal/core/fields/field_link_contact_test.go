package fields

import "testing"

func TestLinkFieldContactSchemes(t *testing.T) {
	field := &FieldDefinition{}
	cases := map[string]bool{
		"mailto:info@example.com": true,
		"tel:+41441234567":        true,
		"TEL:+41441234567":        true,
		"mailto:info":             false,
		"tel:":                    false,
		"tel:+41 44 123":          false,
		"fax:+41441234567":        false,
		"javascript:alert(1)":     false,
		"/kontakt":                true,
		"https://example.com/x":   true,
	}
	for text, want := range cases {
		_, code := validateLinkField(field, text)
		got := code == ""
		if got != want {
			t.Errorf("%q: valid=%v, want %v (code %q)", text, got, want, code)
		}
	}
}
