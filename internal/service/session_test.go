package service_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alexedwards/scs/pgxstore"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestSessionRoundtrip(t *testing.T) {
	db := dbtest.New(t)

	// No background cleanup in tests; the database is dropped afterwards.
	store := pgxstore.NewWithCleanupInterval(db.Pool, 0)
	defer store.StopCleanup()
	manager := service.NewSessionManagerWithStore(store, false)

	const userID = int64(42)
	write := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		manager.Put(r.Context(), "user_id", userID)
	})
	read := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := manager.GetInt64(r.Context(), "user_id"); got != userID {
			t.Errorf("user_id = %d, want %d", got, userID)
		}
	})

	recorder := httptest.NewRecorder()
	manager.LoadAndSave(write).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	setCookie := recorder.Header().Get("Set-Cookie")
	if setCookie == "" {
		t.Fatal("session cookie must be set")
	}
	if got := recorder.Result().StatusCode; got != http.StatusOK {
		t.Fatalf("status = %d", got)
	}

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Cookie", extractSessionCookie(t, setCookie))
	recorder = httptest.NewRecorder()
	manager.LoadAndSave(read).ServeHTTP(recorder, request)
}

// extractSessionCookie returns the "session=<token>" part of a Set-Cookie
// header.
func extractSessionCookie(t *testing.T, setCookie string) string {
	t.Helper()
	pair, _, _ := strings.Cut(setCookie, ";")
	name, value, found := strings.Cut(pair, "=")
	if !found || name != "session" || value == "" {
		t.Fatalf("unexpected Set-Cookie: %s", setCookie)
	}
	return pair
}
