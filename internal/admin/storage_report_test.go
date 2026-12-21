package admin_test

import (
	"net/http"
	"os"
	"testing"
)

func TestStorageReportAccess(t *testing.T) {
	handler, auth, db, state := testState(t)
	if err := os.MkdirAll(state.Config.StorageDir(), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	check := func(cookie string, want int) {
		t.Helper()
		code, result := apiRequest(t, handler, cookie, http.MethodGet, "/admin/api/v1/settings/storage", "", nil)
		if code != want {
			t.Fatalf("storage status %d want %d: %v", code, want, result)
		}
	}
	check("", 401)
	cookie, _ := loggedInAPISession(t, handler)
	check(cookie, 200)
	if _, err := db.Pool.Exec(db.Ctx, `UPDATE users SET is_admin=false WHERE username='admin'`); err != nil {
		t.Fatal(err)
	}
	check(cookie, 403)
}
