package admin

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRichTextActionResponseIsSanitized(t *testing.T) {
	bundle := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"text":"<p>ok</p><img src=x onerror=alert(1)><script>alert(2)</script>","usage":3}`)
	})
	recorder := httptest.NewRecorder()
	serveSanitizedRichTextAction(recorder, httptest.NewRequest(http.MethodPost, "/x", nil), bundle)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	var body struct {
		Text  string `json:"text"`
		Usage int    `json:"usage"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if strings.Contains(body.Text, "onerror") || strings.Contains(body.Text, "script") || !strings.Contains(body.Text, "<p>ok</p>") {
		t.Fatalf("text = %q", body.Text)
	}
	if body.Usage != 3 {
		t.Fatalf("other members must survive, usage = %d", body.Usage)
	}
}

func TestRichTextActionRejectsNonJSONAndKeepsErrors(t *testing.T) {
	html := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `<img src=x onerror=alert(1)>`)
	})
	recorder := httptest.NewRecorder()
	serveSanitizedRichTextAction(recorder, httptest.NewRequest(http.MethodPost, "/x", nil), html)
	if recorder.Code != http.StatusBadGateway {
		t.Fatalf("non-JSON answer status = %d", recorder.Code)
	}
	failing := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "quota", http.StatusTooManyRequests)
	})
	recorder = httptest.NewRecorder()
	serveSanitizedRichTextAction(recorder, httptest.NewRequest(http.MethodPost, "/x", nil), failing)
	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("error status = %d", recorder.Code)
	}
}
