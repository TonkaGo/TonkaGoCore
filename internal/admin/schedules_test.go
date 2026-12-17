package admin_test

// Schedules (planned publishing): CRUD endpoints and the dispatcher
// executing due actions.

import (
	"net/http"
	"testing"
	"time"
)

func TestAPISchedules(t *testing.T) {
	handler, auth, db, state := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// Create a page and save editables (the scheduled publish uses the
	// draft editables).
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{"parent_id": 1,
		"site_id": 1, "key": "scheduled", "type": "document",
	})
	if code != http.StatusCreated {
		t.Fatalf("create document = %d, %v", code, created)
	}
	document := apiMap(t, created)
	documentID := int(document["id"].(float64))
	base := "/admin/api/v1/elements/document/" + itoa(documentID)

	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents/"+itoa(documentID)+"/save", token, map[string]any{
		"editables": []map[string]any{
			{"name": "headline", "type": "input", "data": map[string]any{"text": "Geplant"}},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("save = %d", code)
	}

	// Past scheduled times are rejected (they would fire at the
	// next dispatcher pass instead of at a planned moment).
	past := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	code, body := apiRequest(t, handler, cookies, http.MethodPost, base+"/schedules", token, map[string]any{
		"action": "delete", "scheduled_at": past,
	})
	if code != http.StatusBadRequest {
		t.Fatalf("past schedule = %d, %v", code, body)
	}

	// Schedule a publish for the future; the test backdates the row
	// in the DB to make it due.
	due := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	backdateSchedules := func() {
		t.Helper()
		if _, err := db.Pool.Exec(db.Ctx, "UPDATE element_schedules SET scheduled_at = now() - interval '1 minute' WHERE executed_at IS NULL"); err != nil {
			t.Fatalf("backdate schedules: %v", err)
		}
	}
	code, body = apiRequest(t, handler, cookies, http.MethodPost, base+"/schedules", token, map[string]any{
		"action": "publish", "scheduled_at": due,
	})
	if code != http.StatusCreated {
		t.Fatalf("add schedule = %d, %v", code, body)
	}
	schedule := apiMap(t, body)
	scheduleID := int(schedule["id"].(float64))

	// The list shows it (pending, no executed_at).
	code, body = apiRequest(t, handler, cookies, http.MethodGet, base+"/schedules", "", nil)
	if code != http.StatusOK {
		t.Fatalf("list schedules = %d, %v", code, body)
	}
	rows, _ := body.([]any)
	if len(rows) != 1 {
		t.Fatalf("schedules = %v", body)
	}

	// The dispatcher executes the due schedule.
	backdateSchedules()
	count, err := state.Schedules.ExecuteDue(db.Ctx, 100)
	if err != nil {
		t.Fatalf("execute due: %v", err)
	}
	if count != 1 {
		t.Fatalf("executed = %d, want 1", count)
	}

	// The document is published now.
	code, detail := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/documents/"+itoa(documentID), "", nil)
	if code != http.StatusOK || apiMap(t, detail)["published"] != true {
		t.Fatalf("after schedule publish = %d, %v", code, detail)
	}

	// The schedule carries the execution marker.
	code, body = apiRequest(t, handler, cookies, http.MethodGet, base+"/schedules", "", nil)
	rows, _ = body.([]any)
	first, _ := rows[0].(map[string]any)
	if code != http.StatusOK || first["executed_at"] == nil {
		t.Fatalf("after execute = %d, %v", code, body)
	}

	// Unpublish scheduling works the same way.
	code, body = apiRequest(t, handler, cookies, http.MethodPost, base+"/schedules", token, map[string]any{
		"action": "unpublish", "scheduled_at": due,
	})
	if code != http.StatusCreated {
		t.Fatalf("add unpublish schedule = %d, %v", code, body)
	}
	backdateSchedules()
	if _, err := state.Schedules.ExecuteDue(db.Ctx, 100); err != nil {
		t.Fatalf("execute unpublish: %v", err)
	}
	code, detail = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/documents/"+itoa(documentID), "", nil)
	if code != http.StatusOK || apiMap(t, detail)["published"] != false {
		t.Fatalf("after schedule unpublish = %d, %v", code, detail)
	}

	// Invalid action is rejected.
	code, body = apiRequest(t, handler, cookies, http.MethodPost, base+"/schedules", token, map[string]any{
		"action": "explode", "scheduled_at": due,
	})
	if code != http.StatusBadRequest {
		t.Fatalf("invalid action = %d, %v", code, body)
	}

	// Executed schedules can be cleaned up (archive) but not edited.
	code, body = apiRequest(t, handler, cookies, http.MethodPut, base+"/schedules/"+itoa(scheduleID), token, map[string]any{
		"action": "unpublish", "scheduled_at": due,
	})
	if code != http.StatusNotFound {
		t.Fatalf("update executed = %d, %v", code, body)
	}
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, base+"/schedules/"+itoa(scheduleID), token, nil)
	if code != http.StatusOK {
		t.Fatalf("delete executed (archive cleanup) = %d, %v", code, body)
	}

	// Pending schedules can be edited (action, time, pinned version).
	code, body = apiRequest(t, handler, cookies, http.MethodPost, base+"/schedules", token, map[string]any{
		"action": "publish", "scheduled_at": due,
	})
	if code != http.StatusCreated {
		t.Fatalf("add editable schedule = %d, %v", code, body)
	}
	editableID := int(apiMap(t, body)["id"].(float64))
	later := time.Now().UTC().Add(2 * time.Hour).Format(time.RFC3339)
	code, body = apiRequest(t, handler, cookies, http.MethodPut, base+"/schedules/"+itoa(editableID), token, map[string]any{
		"action": "unpublish", "scheduled_at": later, "version_number": 2,
	})
	if code != http.StatusOK {
		t.Fatalf("update pending = %d, %v", code, body)
	}
	updated := apiMap(t, body)
	if updated["action"] != "unpublish" || updated["version_number"] != float64(2) {
		t.Fatalf("updated schedule = %v", updated)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodGet, base+"/schedules", "", nil)
	if code != http.StatusOK {
		t.Fatalf("list after update = %d, %v", code, body)
	}
	found := false
	for _, row := range body.([]any) {
		entry := row.(map[string]any)
		if int(entry["id"].(float64)) == editableID {
			found = true
			if entry["action"] != "unpublish" || entry["version_number"] != float64(2) {
				t.Fatalf("persisted update = %v", entry)
			}
		}
	}
	if !found {
		t.Fatalf("updated schedule missing in list: %v", body)
	}

	// Assets are not schedulable.
	code, created = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/assets", token, map[string]any{
		"kind": "folder", "filename": "assets",
	})
	if code != http.StatusCreated {
		t.Fatalf("create asset = %d, %v", code, created)
	}
	assetID := int(apiMap(t, created)["id"].(float64))
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/elements/asset/"+itoa(assetID)+"/schedules", token, map[string]any{
		"action": "publish", "scheduled_at": due,
	})
	if code != http.StatusBadRequest {
		t.Fatalf("asset schedule = %d", code)
	}

	// A save-only editor cannot plan publish/unpublish/delete
	// actions: the scheduled action's own right is required.
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users", token, map[string]any{
		"username": "saver", "email": "saver@example.com", "display_name": "Saver",
		"password": "Korrekt-Pferd-42-Batterie!", "language": "de", "is_admin": false,
	})
	if code != http.StatusCreated {
		t.Fatalf("create saver = %d", code)
	}
	code, created = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/roles", token, map[string]any{
		"name": "Saver", "permissions": []string{},
		"workspaces": []map[string]any{
			{"element_type": "document", "path_prefix": "/", "can_list": true, "can_view": true, "can_save": true},
		},
	})
	if code != http.StatusCreated {
		t.Fatalf("create saver role = %d, %v", code, created)
	}
	roleID := int(apiMap(t, created)["id"].(float64))
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users/2/roles/"+itoa(roleID), token, nil)
	if code != http.StatusOK {
		t.Fatalf("assign saver role = %d", code)
	}
	saverCookies, saverToken := loginAs(t, handler, "saver", "Korrekt-Pferd-42-Batterie!")
	for _, action := range []string{"publish", "unpublish", "delete"} {
		code, body = apiRequest(t, handler, saverCookies, http.MethodPost, base+"/schedules", saverToken, map[string]any{
			"action": action, "scheduled_at": due,
		})
		if code != http.StatusForbidden {
			t.Fatalf("save-only editor schedules %s = %d, %v", action, code, body)
		}
	}
}
