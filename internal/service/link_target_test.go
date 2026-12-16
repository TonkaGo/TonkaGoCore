package service

import "testing"

func TestValidateLinkTargetContactSchemes(t *testing.T) {
	cases := map[string]bool{
		"mailto:info@example.com": true,
		"tel:+41441234567":        true,
		"mailto:info":             false,
		"tel:+41 44 123":          false,
		"fax:+41441234567":        false,
		"https://example.com":     true,
		"javascript:alert(1)":     false,
	}
	for target, want := range cases {
		err := validateLinkTarget(target)
		if (err == nil) != want {
			t.Errorf("%q: err=%v, want valid=%v", target, err, want)
		}
	}
}
