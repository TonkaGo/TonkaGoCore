package admin_test

import (
	"net/http"
	"testing"
	"time"
)

// Planning an action needs the right of that action: an editor with
// only the save right could otherwise publish or delete with a delay.
func TestScheduleNeedsActionRight(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	editor, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "Korrekt-Pferd-42-Batterie!", "Editor", false)
	if err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{
		"parent_id": 1, "site_id": 1, "key": "planned", "type": "document"})
	if code != http.StatusCreated {
		t.Fatalf("create = %d, %v", code, created)
	}
	path := "/admin/api/v1/elements/document/" + itoa(int(apiMap(t, created)["id"].(float64))) + "/schedules"
	code, role := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/roles", token, map[string]any{
		"name": "editor", "permissions": []string{},
		"workspaces": []map[string]any{{"element_type": "document", "path_prefix": "/", "can_list": true, "can_view": true, "can_save": true}},
	})
	if code != http.StatusCreated {
		t.Fatalf("role = %d, %v", code, role)
	}
	if code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users/"+itoa(int(editor.ID))+"/roles/"+itoa(int(apiMap(t, role)["id"].(float64))), token, nil); code != http.StatusOK {
		t.Fatalf("assign = %d, %v", code, body)
	}
	editorCookies, editorToken := loginAs(t, handler, "editor", "Korrekt-Pferd-42-Batterie!")
	for _, action := range []string{"publish", "unpublish", "delete"} {
		code, body := apiRequest(t, handler, editorCookies, http.MethodPost, path, editorToken, map[string]any{
			"action": action, "scheduled_at": time.Now().UTC().Add(time.Hour).Format(time.RFC3339)})
		if code != http.StatusForbidden {
			t.Fatalf("editor schedules %s = %d, %v", action, code, body)
		}
	}
}
