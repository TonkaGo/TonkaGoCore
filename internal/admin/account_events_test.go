package admin_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/eventbus"
)

// Every account and role change leaves an admin-only event with the
// acting user, and never a password or an e-mail address.
func TestAccountAndRoleChangesAreLogged(t *testing.T) {
	handler, auth, db, state := testState(t)
	state.EventBus = eventbus.New(db.Pool)
	const password, replacement = "Korrekt-Pferd-42-Batterie!", "Anderes-Pferd-43-Batterie!"
	admin, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", password, "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	call := func(method, path string, body any, want int) any {
		t.Helper()
		code, answer := apiRequest(t, handler, cookies, method, "/admin/api/v1"+path, token, body)
		if code != want {
			t.Fatalf("%s %s = %d, %v", method, path, code, answer)
		}
		return answer
	}

	user := apiMap(t, call(http.MethodPost, "/users", map[string]any{
		"username": "bob", "email": "bob@example.com", "display_name": "Bob", "password": password, "language": "de",
	}, http.StatusCreated))
	userPath := fmt.Sprintf("/users/%v", user["id"])
	call(http.MethodPut, userPath, map[string]any{"email": "robert@example.com", "display_name": "Bob", "language": "de", "active": true}, http.StatusOK)
	call(http.MethodPost, userPath+"/password", map[string]any{"password": replacement}, http.StatusNoContent)
	role := apiMap(t, call(http.MethodPost, "/roles", map[string]any{"name": "Editors", "permissions": []string{"assets.upload"}}, http.StatusCreated))
	rolePath := fmt.Sprintf("/roles/%v", role["id"])
	call(http.MethodPut, rolePath, map[string]any{"name": "Editors", "permissions": []string{"users.manage"}}, http.StatusOK)
	call(http.MethodPost, userPath+rolePath, nil, http.StatusOK)
	call(http.MethodDelete, userPath+rolePath, nil, http.StatusOK)
	call(http.MethodDelete, rolePath, nil, http.StatusOK)

	// A rejected change must not look like a successful one.
	call(http.MethodPost, "/roles", map[string]any{"name": "Broken", "permissions": []string{"root.access"}}, http.StatusBadRequest)

	rows, err := db.Pool.Query(db.Ctx, `SELECT name, user_id, security, data FROM event_log WHERE name LIKE 'security.%' AND name <> 'security.login' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		var actor int64
		var security bool
		var payload []byte
		if err := rows.Scan(&name, &actor, &security, &payload); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
		if actor != admin.ID || !security {
			t.Errorf("%s: actor %d, security %v", name, actor, security)
		}
		for _, secret := range []string{password, replacement, "@example.com"} {
			if strings.Contains(string(payload), secret) {
				t.Errorf("%s leaks %q", name, secret)
			}
		}
		var data map[string]any
		if err := json.Unmarshal(payload, &data); err != nil {
			t.Fatal(err)
		}
		switch name {
		case "security.user_update":
			if fmt.Sprint(data["changes"]) != "[email]" {
				t.Errorf("user changes = %v", data)
			}
		case "security.role_update":
			if fmt.Sprint(data["permissions_added"], data["permissions_removed"]) != "[users.manage] [assets.upload]" {
				t.Errorf("role changes = %v", data)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := "security.user_create security.user_update security.user_password_reset security.role_create security.role_update security.role_assign security.role_unassign security.role_delete"
	if got := strings.Join(names, " "); got != want {
		t.Fatalf("events:\n%s\nwant\n%s", got, want)
	}
}
