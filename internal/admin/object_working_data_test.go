package admin_test

import (
	"fmt"
	"net/http"
	"testing"
)

// An editor that opens a published object with a newer draft must get the
// draft, or saving would drop it.
func TestAPIObjectWorkingData(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	call := func(method, path string, body any, want int) map[string]any {
		t.Helper()
		code, result := apiRequest(t, handler, cookies, method, "/admin/api/v1"+path, token, body)
		if code != want {
			t.Fatalf("%s %s = %d: %v", method, path, code, result)
		}
		return apiMap(t, result)
	}
	call(http.MethodPost, "/classes", map[string]any{"name": "Tent", "key": "tent", "definition": map[string]any{"fields": []map[string]any{
		{"name": "title", "type": "input"}, {"name": "secret", "type": "password"},
	}}}, http.StatusCreated)
	id := int(call(http.MethodPost, "/objects", map[string]any{"kind": "object", "key": "tent", "class": "tent",
		"data": map[string]any{"title": "Published", "secret": "Korrekt-Pferd-42"}}, http.StatusCreated)["id"].(float64))
	object := fmt.Sprintf("/objects/%d", id)
	call(http.MethodPost, object+"/publish", map[string]any{"base_version": 1}, http.StatusOK)
	call(http.MethodPut, object, map[string]any{"base_version": 2, "data": map[string]any{"title": "Draft"}}, http.StatusOK)

	detail := call(http.MethodGet, object, nil, http.StatusOK)
	if got := detail["object"].(map[string]any)["data"].(map[string]any)["title"]; got != "Published" {
		t.Errorf("object.data = %v", got)
	}
	working := detail["working_data"].(map[string]any)
	if working["title"] != "Draft" {
		t.Errorf("working_data = %v", working)
	}
	if _, exposed := working["secret"]; exposed {
		t.Error("working_data contains a password")
	}
}
