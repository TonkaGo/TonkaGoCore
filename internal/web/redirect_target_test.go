package web

import "testing"

func TestValidRedirectTargetRejectsControlCharacters(t *testing.T) {
	cases := map[string]bool{
		"/ziel":                   true,
		"/ziel?x=1":               true,
		"https://example.com/a":   true,
		"/\t/evil.example":        false,
		"/\x0b/evil.example":      false,
		"//evil.example":          false,
		"/\\evil.example":         false,
		"javascript:alert(1)":     false,
		"/a\x7fb":                 false,
		"https:///missing-host":   false,
		"ftp://example.com/file":  false,
	}
	for target, want := range cases {
		if got := validRedirectTarget(target); got != want {
			t.Errorf("validRedirectTarget(%q) = %v, want %v", target, got, want)
		}
	}
}
