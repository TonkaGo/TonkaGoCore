package admin_test

// Document convert (editor-style): page ↔ snippet ↔ link with guards.

import (
	"net/http"
	"testing"
)

func TestAPIDocumentConvert(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// A draft page with editables.
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{"parent_id": 1,
		"site_id": 1, "key": "convertible", "type": "document",
	})
	if code != http.StatusCreated {
		t.Fatalf("create = %d, %v", code, created)
	}
	documentID := int(apiMap(t, created)["id"].(float64))
	idPath := "/admin/api/v1/documents/" + itoa(documentID)

	// A child so the root guard and child guard have material.
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{
		"site_id": 1, "key": "child", "type": "document", "parent_id": documentID,
	})
	if code != http.StatusCreated {
		t.Fatalf("create child = %d", code)
	}

	// Converting with children is refused.
	code, body := apiRequest(t, handler, cookies, http.MethodPost, idPath+"/convert", token, map[string]any{"type": "snippet"})
	if code != http.StatusConflict {
		t.Fatalf("convert with children = %d, %v", code, body)
	}

	// Without children the convert works: page → snippet. (Create a
	// childless subpage for the real flow; roots refuse conversion.)
	code, created = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{
		"site_id": 1, "key": "convertible2", "type": "document", "parent_id": documentID,
	})
	if code != http.StatusCreated {
		t.Fatalf("create second = %d", code)
	}
	secondID := int(apiMap(t, created)["id"].(float64))
	secondPath := "/admin/api/v1/documents/" + itoa(secondID)
	code, body = apiRequest(t, handler, cookies, http.MethodPost, secondPath+"/convert", token, map[string]any{"type": "snippet"})
	if code != http.StatusOK || apiMap(t, body)["type"] != "snippet" {
		t.Fatalf("convert to snippet = %d, %v", code, body)
	}

	// Convert a snippet to a link: editables are cleared and the link
	// validation applies at publish time.
	code, body = apiRequest(t, handler, cookies, http.MethodPost, secondPath+"/convert", token, map[string]any{"type": "link"})
	if code != http.StatusOK || apiMap(t, body)["type"] != "link" {
		t.Fatalf("convert to link = %d, %v", code, body)
	}
	code, detail := apiRequest(t, handler, cookies, http.MethodGet, secondPath, "", nil)
	if code != http.StatusOK {
		t.Fatalf("detail after convert = %d", code)
	}
	editables, _ := apiMap(t, detail)["editables"].([]any)
	if len(editables) != 0 {
		t.Fatalf("editables after link convert = %v", editables)
	}

	// Unknown type is rejected.
	code, body = apiRequest(t, handler, cookies, http.MethodPost, secondPath+"/convert", token, map[string]any{"type": "hardlink"})
	if code != http.StatusBadRequest {
		t.Fatalf("unknown type = %d, %v", code, body)
	}

	// Publishing the link without a target is refused (validation).
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, secondPath+"/publish", token, map[string]any{"editables": []any{}})
	if code != http.StatusBadRequest {
		t.Fatalf("publish link without target = %d", code)
	}

	// The convert recorded a version.
	code, history := apiRequest(t, handler, cookies, http.MethodGet, secondPath+"/versions", "", nil)
	rows, _ := history.([]any)
	if code != http.StatusOK || len(rows) < 2 {
		t.Fatalf("versions after convert = %d, %v", code, history)
	}

	// Root documents cannot be converted (the site root page).
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents/1/convert", token, map[string]any{"type": "link"})
	if code != http.StatusConflict {
		t.Fatalf("root convert = %d", code)
	}

	// Deleting the test documents cleans up (children first).
	code, list := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/documents?parent_id="+itoa(documentID), "", nil)
	if code != http.StatusOK {
		t.Fatalf("list children = %d", code)
	}
	childrenPath := "/admin/api/v1/documents?parent_id=" + itoa(documentID)
	if code, tagged := apiRequest(t, handler, cookies, http.MethodGet, childrenPath+"&tag=999999", "", nil); code != http.StatusOK || len(tagged.([]any)) != 0 {
		t.Fatalf("children with an unused tag = %d, %v", code, tagged)
	}
	if code, _ := apiRequest(t, handler, cookies, http.MethodGet, childrenPath+"&tag=x", "", nil); code != http.StatusBadRequest {
		t.Fatalf("children with a broken tag = %d", code)
	}
	for _, entry := range list.([]any) {
		childID := int(apiMap(t, entry)["id"].(float64))
		code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/documents/"+itoa(childID), token, nil)
		if code != http.StatusNoContent {
			t.Fatalf("delete child = %d", code)
		}
	}
	for _, id := range []int{documentID} {
		code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/documents/"+itoa(id)+"?force=true", token, nil)
		if code != http.StatusNoContent {
			t.Fatalf("delete = %d", code)
		}
	}
}
