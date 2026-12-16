package htmlsan

import (
	"strings"
	"testing"
)

func TestSanitizeKeepsContactLinks(t *testing.T) {
	cases := map[string]bool{
		`<a href="mailto:info@example.com">m</a>`: true,
		`<a href="tel:+41441234567">t</a>`:         true,
		`<a href="fax:+41441234567">f</a>`:         false,
		`<a href="javascript:alert(1)">j</a>`:      false,
	}
	for markup, keepsHref := range cases {
		out := Sanitize(markup)
		if strings.Contains(out, `href=`) != keepsHref {
			t.Errorf("%s -> %s (href kept: %v, want %v)", markup, out, !keepsHref, keepsHref)
		}
	}
}
