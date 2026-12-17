package admin_test

import (
	"net/http"
	"testing"
)

func TestAPIUsersAdministration(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// List shows the admin.
	code, list := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/users", "", nil)
	if code != http.StatusOK {
		t.Fatalf("list = %d", code)
	}
	users, _ := list.([]any)
	if len(users) != 1 {
		t.Fatalf("users = %v", list)
	}

	// Create a second user.
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users", token, map[string]any{
		"username": "bob", "email": "bob@example.com", "display_name": "Bob",
		"password": "Korrekt-Pferd-42-Batterie!", "language": "de", "is_admin": false,
	})
	if code != http.StatusCreated {
		t.Fatalf("create = %d, %v", code, created)
	}
	bob := apiMap(t, created)
	if bob["username"] != "bob" || bob["is_admin"] != false {
		t.Fatalf("created = %v", created)
	}
	if bob["password_hash"] != nil {
		t.Fatal("password hash must never be serialized")
	}

	// Short password is rejected with field errors.
	code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users", token, map[string]any{
		"username": "x", "email": "x@example.com", "display_name": "X", "password": "short",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("short password = %d, %v", code, body)
	}
	fields := parseError(t, apiMap(t, body)).Error.Fields
	if fields == nil || fields["password"] == nil {
		t.Fatalf("field errors = %v", body)
	}

	// Update the profile (deactivate Bob).
	code, updated := apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/users/2", token, map[string]any{
		"email": "bob2@example.com", "display_name": "Bob B.", "language": "en", "active": false,
	})
	if code != http.StatusOK || apiMap(t, updated)["active"] != false {
		t.Fatalf("update = %d, %v", code, updated)
	}

	// Deactivated user cannot log in.
	if _, err := loginExpect(t, handler, "bob", "Korrekt-Pferd-42-Batterie!", http.StatusUnauthorized); err != nil {
		t.Fatalf("loginExpect: %v", err)
	}

	// Password reset plus reactivation lets Bob in again.
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users/2/password", token, map[string]any{
		"password": "Korrekt-Pferd-42-Batterie!",
	})
	if code != http.StatusNoContent {
		t.Fatalf("password reset = %d", code)
	}
	code, _ = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/users/2", token, map[string]any{
		"email": "bob2@example.com", "display_name": "Bob B.", "language": "en", "active": true,
	})
	if code != http.StatusOK {
		t.Fatalf("reactivation = %d", code)
	}
	if _, err := loginExpect(t, handler, "bob", "Korrekt-Pferd-42-Batterie!", http.StatusOK); err != nil {
		t.Fatalf("loginExpect: %v", err)
	}

	// Non-admin without the permission is forbidden.
	editorCookies, editorToken := loginAs(t, handler, "bob", "Korrekt-Pferd-42-Batterie!")
	code, body = apiRequest(t, handler, editorCookies, http.MethodGet, "/admin/api/v1/users", editorToken, nil)
	if code != http.StatusForbidden || parseError(t, apiMap(t, body)).Error.Code != "forbidden" {
		t.Fatalf("denied list = %d, %v", code, body)
	}

	// The last active admin cannot be deactivated.
	code, body = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/users/1", token, map[string]any{
		"email": "admin@example.com", "display_name": "Admin", "language": "de", "active": false,
	})
	if code != http.StatusConflict {
		t.Fatalf("deactivate last admin = %d, %v", code, body)
	}

	// A non-admin users.manage holder cannot change admin accounts
	// (deactivate them or divert their email), but can manage
	// regular users.
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users", token, map[string]any{
		"username": "manager", "email": "manager@example.com", "display_name": "Manager",
		"password": "Korrekt-Pferd-42-Batterie!", "language": "de", "is_admin": false,
	})
	if code != http.StatusCreated {
		t.Fatalf("create manager = %d", code)
	}
	code, created = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/roles", token, map[string]any{
		"name": "Manager", "permissions": []string{"users.manage"}, "workspaces": []map[string]any{},
	})
	if code != http.StatusCreated {
		t.Fatalf("create manager role = %d, %v", code, created)
	}
	roleID := int(apiMap(t, created)["id"].(float64))
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users/3/roles/"+itoa(roleID), token, nil)
	if code != http.StatusOK {
		t.Fatalf("assign manager role = %d", code)
	}
	managerCookies, managerToken := loginAs(t, handler, "manager", "Korrekt-Pferd-42-Batterie!")
	for _, update := range []map[string]any{
		{"email": "hijacked@example.com", "display_name": "Admin", "language": "de", "active": true},
		{"email": "admin@example.com", "display_name": "Admin", "language": "de", "active": false},
	} {
		code, body = apiRequest(t, handler, managerCookies, http.MethodPut, "/admin/api/v1/users/1", managerToken, update)
		if code != http.StatusForbidden {
			t.Fatalf("manager updates admin = %d, %v", code, body)
		}
	}
	code, body = apiRequest(t, handler, managerCookies, http.MethodPost, "/admin/api/v1/users/1/password", managerToken, map[string]any{
		"password": "Korrekt-Pferd-42-Batterie!",
	})
	_ = body
	if code != http.StatusForbidden && code != http.StatusUnauthorized {
		t.Fatalf("manager resets admin password = %d", code)
	}
	code, _ = apiRequest(t, handler, managerCookies, http.MethodPut, "/admin/api/v1/users/2", managerToken, map[string]any{
		"email": "bob3@example.com", "display_name": "Bob B.", "language": "en", "active": true,
	})
	if code != http.StatusOK {
		t.Fatalf("manager updates regular user = %d", code)
	}
}

func loginExpect(t *testing.T, handler http.Handler, username, password string, wantStatus int) (any, error) {
	t.Helper()
	code, body := apiRequest(t, handler, "", http.MethodPost, "/admin/api/v1/auth/login", "", map[string]any{
		"username": username,
		"password": password,
	})
	if code != wantStatus {
		t.Fatalf("login %s = %d, want %d (body %v)", username, code, wantStatus, body)
	}
	return body, nil
}
