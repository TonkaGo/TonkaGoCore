package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// captchaAgainst answers every verification with the given values.
func captchaAgainst(t *testing.T, provider, secret string, answer map[string]any) *Captcha {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(server.Close)
	captcha := NewCaptcha(CaptchaConfig{Provider: provider, SiteKey: "site", Secret: secret})
	captcha.verifyURL = server.URL
	return captcha
}

func TestCaptchaActionOfFormName(t *testing.T) {
	const long = "registration-for-the-summer-school-2027"
	for _, test := range []struct {
		provider, name, action string
		ok                     bool
	}{
		{"recaptcha-v3", "trial-lesson", "trial_lesson", true},
		{"recaptcha-v3", "trial-lesson", "contact", false},
		{"turnstile", "trial-lesson", "trial_lesson", true},
		{"turnstile", long, "registration_for_the_summer_scho", true},
		{"turnstile", "contact", "newsletter", false},
		{"hcaptcha", "contact", "", true},
	} {
		captcha := captchaAgainst(t, test.provider, "secret", map[string]any{
			"success": true, "score": 0.9, "action": test.action, "hostname": "www.example.com",
		})
		err := captcha.Verify(context.Background(), "token", "", "www.example.com", test.name)
		if (err == nil) != test.ok {
			t.Errorf("%s: form %q with action %q: %v", test.provider, test.name, test.action, err)
		}
	}
}

func TestCaptchaPublicTestKeys(t *testing.T) {
	for provider, secret := range map[string]string{
		"recaptcha-v2": "6LeIxAcTAAAAAGG-vFI1TnRWxMZNFuojJ4WifJWe",
		"turnstile":    "1x0000000000000000000000000000000AA",
		"hcaptcha":     "0x0000000000000000000000000000000000000000",
	} {
		foreign := map[string]any{"success": true, "hostname": "provider.example"}
		if err := captchaAgainst(t, provider, secret, foreign).Verify(context.Background(), "token", "", "localhost:8080", "contact"); err != nil {
			t.Errorf("%s test key: %v", provider, err)
		}
		if err := captchaAgainst(t, provider, "own-secret", foreign).Verify(context.Background(), "token", "", "localhost:8080", "contact"); err == nil {
			t.Errorf("%s accepts a token of another host", provider)
		}
		if err := captchaAgainst(t, provider, secret, map[string]any{"success": false}).Verify(context.Background(), "token", "", "localhost:8080", "contact"); err == nil {
			t.Errorf("%s test key accepts a refused token", provider)
		}
	}
}

func TestWrongSecretKey(t *testing.T) {
	for _, test := range []struct {
		name    string
		status  int
		answer  string
		refused bool
	}{
		{"turnstile", http.StatusBadRequest, `{"success":false,"error-codes":["invalid-input-secret"]}`, true},
		{"right key", http.StatusOK, `{"success":false,"error-codes":["invalid-input-response"]}`, false},
		{"outage", http.StatusBadGateway, `{"error-codes":["invalid-input-secret"]}`, false},
		{"no JSON", http.StatusBadRequest, `<html>`, false},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(test.status)
			_, _ = w.Write([]byte(test.answer))
		}))
		captcha := NewCaptcha(CaptchaConfig{Provider: "turnstile", SiteKey: "site", Secret: "secret"})
		captcha.verifyURL = server.URL
		if got := captcha.refusesSecret(t.Context()); got != test.refused {
			t.Errorf("%s: refused = %v", test.name, got)
		}
		if captcha.Verify(t.Context(), "token", "", "", "contact") == nil {
			t.Errorf("%s: token accepted", test.name)
		}
		server.Close()
	}
}
