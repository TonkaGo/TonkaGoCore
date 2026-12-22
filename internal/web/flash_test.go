package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

const webFlashSecret = "0123456789012345678901234567890123456789012345678901234567890123456"

func newFlashRenderer() *SiteRenderer {
	return &SiteRenderer{State: &service.AppState{Config: service.Config{SessionSecret: webFlashSecret}}}
}

func flashCookieOf(t *testing.T, recorder *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == newFlashRenderer().flashCookieName() {
			return cookie
		}
	}
	t.Fatalf("flash cookie not set: %+v", recorder.Result().Cookies())
	return nil
}

func TestFlashCookieRoundTrip(t *testing.T) {
	renderer := newFlashRenderer()

	recorder := httptest.NewRecorder()
	renderer.setFlashCookie(recorder, "Danke für Ihre Einsendung!", time.Now())
	cookie := flashCookieOf(t, recorder)
	if cookie.Value == "" {
		t.Fatalf("empty flash cookie value")
	}

	// A signed cookie is read once and cleared for the response.
	request := httptest.NewRequest("GET", "/", nil)
	request.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
	response := httptest.NewRecorder()
	message, ok := renderer.readFlash(response, request)
	if !ok || message != "Danke für Ihre Einsendung!" {
		t.Fatalf("read flash = %q, %v", message, ok)
	}
	cleared := false
	for _, set := range response.Result().Cookies() {
		if set.Name == cookie.Name && set.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Fatalf("flash cookie not cleared")
	}

	// A tampered value yields no message and is cleared.
	request = httptest.NewRequest("GET", "/", nil)
	request.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value + "x"})
	response = httptest.NewRecorder()
	if _, ok := renderer.readFlash(response, request); ok {
		t.Fatalf("tampered flash accepted")
	}

	// A cookie without a secret fails safe (no message, cookie cleared).
	broken := &SiteRenderer{State: &service.AppState{Config: service.Config{SessionSecret: "short"}}}
	request = httptest.NewRequest("GET", "/", nil)
	request.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
	response = httptest.NewRecorder()
	if _, ok := broken.readFlash(response, request); ok {
		t.Fatalf("flash accepted without proper security")
	}
}
