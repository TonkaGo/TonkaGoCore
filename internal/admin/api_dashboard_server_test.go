package admin_test

import (
	"net/http"
	"testing"
)

// The server figures and the installed versions are for administrators only.
func TestDashboardServerAccess(t *testing.T) {
	handler, auth, db, _ := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	updates := func(cookie string, want int) {
		t.Helper()
		for _, name := range []string{"updates", "versions"} {
			if code, result := apiRequest(t, handler, cookie, http.MethodGet, "/admin/api/v1/dashboard/"+name, "", nil); code != want {
				t.Fatalf("%s: status %d want %d: %v", name, code, want, result)
			}
		}
	}
	check := func(cookie string, want int) map[string]any {
		t.Helper()
		code, result := apiRequest(t, handler, cookie, http.MethodGet, "/admin/api/v1/dashboard/server", "", nil)
		if code != want {
			t.Fatalf("status %d want %d: %v", code, want, result)
		}
		figures, _ := result.(map[string]any)
		return figures
	}
	check("", 401)
	updates("", 401)
	cookie, _ := loggedInAPISession(t, handler)
	if result := check(cookie, 200); result["database"] == nil {
		t.Fatalf("result = %v", result)
	}
	updates(cookie, 200)
	if _, err := db.Pool.Exec(db.Ctx, `UPDATE users SET is_admin=false WHERE username='admin'`); err != nil {
		t.Fatal(err)
	}
	if result := check(cookie, 403); result["database"] != nil {
		t.Fatalf("figures leaked: %v", result)
	}
	updates(cookie, 403)
}
