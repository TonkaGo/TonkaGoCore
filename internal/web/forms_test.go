package web

import "testing"

func TestFormRedirectsStayLocal(t *testing.T) {
	for _, target := range []string{"/", "/thank-you?sent=1", "/section#done"} {
		if err := validateFormRedirect(target); err != nil {
			t.Errorf("valid redirect %q: %v", target, err)
		}
	}
	for _, target := range []string{"https://example.test/", "//example.test/", "/%2fexample.test/", "/%5cexample.test/", "relative", "/\r\nLocation: x"} {
		if err := validateFormRedirect(target); err == nil {
			t.Errorf("unsafe redirect accepted: %q", target)
		}
	}
}
