package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWritePublicErrorPages(t *testing.T) {
	for _, tc := range []struct {
		status int
		lang   string
		want   string
	}{
		{http.StatusNotFound, "de-CH", "Seite nicht gefunden"},
		{http.StatusNotFound, "en-US", "Page not found"},
		{http.StatusInternalServerError, "de", "Ein Fehler ist aufgetreten"},
		{http.StatusInternalServerError, "en", "Something went wrong"},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Accept-Language", tc.lang)
		writePublicError(rec, req, tc.status)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("status %d lang %s: code=%d body=%q, want contains %q", tc.status, tc.lang, rec.Code, rec.Body.String(), tc.want)
		}
		if strings.Contains(rec.Body.String(), "internal server error") {
			t.Fatalf("raw error text leaked: %q", rec.Body.String())
		}
	}
}
