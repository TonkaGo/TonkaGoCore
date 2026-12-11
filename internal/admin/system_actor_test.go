package admin_test

import (
	"net/http"
	"testing"
)

func TestSystemObjectHistoryAPI(t *testing.T) {
	handler, auth, db, state := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.test", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookie, token := loggedInAPISession(t, handler)
	code, body := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/classes", token, map[string]any{
		"key": "SystemTest", "name": "SystemTest",
		"definition": map[string]any{"fields": []map[string]any{{"name": "title", "type": "input"}}},
	})
	if code != http.StatusCreated {
		t.Fatalf("create class = %d, %v", code, body)
	}
	object, err := state.Objects.CreateSystemObject(db.Ctx, nil, "system-test", "SystemTest", map[string]any{"title": "Test"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	path := "/admin/api/v1/objects/" + itoa(int(object.ID))
	code, _ = apiRequest(t, handler, "", http.MethodGet, path, "", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("anonymous detail = %d", code)
	}
	code, body = apiRequest(t, handler, cookie, http.MethodGet, path, "", nil)
	if code != http.StatusOK {
		t.Fatalf("object detail = %d, %v", code, body)
	}
	versions, ok := apiMap(t, body)["versions"].([]any)
	if !ok || len(versions) != 1 {
		t.Fatalf("versions = %v", body)
	}
	version := apiMap(t, versions[0])
	if version["actor_kind"] != "system" || version["user_id"] != nil {
		t.Fatalf("version actor = %v", version)
	}
}
