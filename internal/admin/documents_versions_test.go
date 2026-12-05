package admin_test

// Document versions: save/publish versions list and restore into the
// working draft (DB-backed API tests).

import (
	"net/http"
	"testing"
)

func TestAPIDocumentVersions(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "s3cret-password", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// Create a page document (the default site from migration 0013).
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{
		"site_id": 1, "key": "home", "type": "page", "template": "site/pages/default.html",
	})
	if code != http.StatusCreated {
		t.Fatalf("create document = %d, %v", code, created)
	}
	document := apiMap(t, created)
	documentID := int(document["id"].(float64))
	idPath := "/admin/api/v1/documents/" + itoa(documentID)

	// Save editables → save version 1.
	code, saved := apiRequest(t, handler, cookies, http.MethodPost, idPath+"/save", token, map[string]any{
		"editables": []map[string]any{
			{"name": "headline", "type": "input", "data": map[string]any{"text": "Version eins"}},
		},
	})
	if code != http.StatusOK || apiMap(t, saved)["version"].(float64) != 1 {
		t.Fatalf("save = %d, %v", code, saved)
	}

	// Publish → publish version 2.
	code, published := apiRequest(t, handler, cookies, http.MethodPost, idPath+"/publish", token, map[string]any{
		"editables": []map[string]any{
			{"name": "headline", "type": "input", "data": map[string]any{"text": "Version zwei"}},
		},
	})
	if code != http.StatusOK || apiMap(t, published)["version"].(float64) != 2 {
		t.Fatalf("publish = %d, %v", code, published)
	}

	// The version history lists both, newest first.
	code, history := apiRequest(t, handler, cookies, http.MethodGet, idPath+"/versions", "", nil)
	if code != http.StatusOK {
		t.Fatalf("versions = %d, %v", code, history)
	}
	rows, _ := history.([]any)
	if len(rows) != 2 {
		t.Fatalf("versions = %v", history)
	}
	first, _ := rows[0].(map[string]any)
	if first["number"].(float64) != 2 || first["kind"] != "publish" {
		t.Fatalf("newest version = %v", first)
	}

	// Restore version 1 → new save version 3 with restored_from.
	code, restored := apiRequest(t, handler, cookies, http.MethodPost, idPath+"/restore", token, map[string]any{"version": 1})
	if code != http.StatusOK || apiMap(t, restored)["version"].(float64) != 3 {
		t.Fatalf("restore = %d, %v", code, restored)
	}
	code, history = apiRequest(t, handler, cookies, http.MethodGet, idPath+"/versions", "", nil)
	if code != http.StatusOK {
		t.Fatalf("history after restore = %d", code)
	}
	rows, _ = history.([]any)
	if len(rows) != 3 {
		t.Fatalf("history after restore = %v", history)
	}
	first, _ = rows[0].(map[string]any)
	if first["restored_from"].(float64) != 1 {
		t.Fatalf("restored_from = %v", first)
	}

	// The restored editables are the working draft: the editor read
	// (published-only) stays untouched, the preview prefers the draft.
	code, detail := apiRequest(t, handler, cookies, http.MethodGet, idPath, "", nil)
	if code != http.StatusOK {
		t.Fatalf("detail = %d", code)
	}
	editables := apiMap(t, detail)["editables"].([]any)
	if len(editables) != 1 {
		t.Fatalf("live editables = %v", editables)
	}

	// Invalid version numbers are rejected.
	code, body := apiRequest(t, handler, cookies, http.MethodPost, idPath+"/restore", token, map[string]any{"version": 99})
	if code != http.StatusNotFound {
		t.Fatalf("restore missing = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodPost, idPath+"/restore", token, map[string]any{"version": 0})
	if code != http.StatusBadRequest {
		t.Fatalf("restore zero = %d, %v", code, body)
	}
}
