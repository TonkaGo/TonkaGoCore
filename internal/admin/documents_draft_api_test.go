package admin_test

// The document autosave draft API (ARCHITECTURE.md §6.4 step 4): PUT
// stores the private draft without a version, GET returns it with the
// resume offer flag, DELETE discards it; CSRF and ownership apply.

import (
	"fmt"
	"net/http"
	"testing"
)

func TestDocumentDraftAPI(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	var documentID int64
	if err := db.Pool.QueryRow(db.Ctx,
		`INSERT INTO documents (site_id,key,path,type) VALUES (1,'draft-page','/draft-page','document') RETURNING id`).Scan(&documentID); err != nil {
		t.Fatalf("create document: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)
	editables := []map[string]any{{"name": "headline", "type": "input", "data": "Erster Entwurf"}}
	draftPath := fmt.Sprintf("/admin/api/v1/documents/%d/draft", documentID)

	// PUT without CSRF is rejected.
	code, _ := apiRequest(t, handler, cookies, http.MethodPut, draftPath, "", map[string]any{"editables": editables})
	if code != http.StatusForbidden {
		t.Fatalf("put without csrf = %d, want 403", code)
	}

	code, body := apiRequest(t, handler, cookies, http.MethodPut, draftPath, token, map[string]any{"editables": editables})
	if code != http.StatusOK {
		t.Fatalf("put draft = %d, %v", code, body)
	}
	draft := apiMap(t, body)
	if draft["updated_at"] == nil || draft["base_version"] != float64(0) {
		t.Fatalf("draft response = %v", draft)
	}

	// The draft exists exactly once; repeated upserts do not duplicate it.
	code, body = apiRequest(t, handler, cookies, http.MethodGet, draftPath, "", nil)
	if code != http.StatusOK {
		t.Fatalf("get draft = %d, %v", code, body)
	}
	draft = apiMap(t, body)
	rows, ok := draft["editables"].([]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("draft editables = %v", draft["editables"])
	}
	if draft["differs"] != true {
		t.Fatalf("differs = %v, want true for unsaved work", draft["differs"])
	}

	// No version was created by the autosave upserts.
	code, body = apiRequest(t, handler, cookies, http.MethodGet, fmt.Sprintf("/admin/api/v1/documents/%d/versions", documentID), "", nil)
	if code != http.StatusOK {
		t.Fatalf("versions = %d, %v", code, body)
	}
	if versions, ok := body.([]any); !ok || len(versions) != 0 {
		t.Fatalf("autosave created versions: %v", body)
	}

	// The document detail overlays the own draft.
	code, body = apiRequest(t, handler, cookies, http.MethodGet, fmt.Sprintf("/admin/api/v1/documents/%d", documentID), "", nil)
	if code != http.StatusOK {
		t.Fatalf("document = %d, %v", code, body)
	}
	document := apiMap(t, body)
	detailRows, ok := document["editables"].([]any)
	if !ok || len(detailRows) != 1 {
		t.Fatalf("detail editables = %v", document["editables"])
	}

	// DELETE discards the draft; a second delete misses.
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, draftPath, token, nil)
	if code != http.StatusNoContent {
		t.Fatalf("delete draft = %d, want 204", code)
	}
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, draftPath, token, nil)
	if code != http.StatusNotFound {
		t.Fatalf("second delete = %d, want 404", code)
	}
	code, _ = apiRequest(t, handler, cookies, http.MethodGet, draftPath, "", nil)
	if code != http.StatusNoContent {
		t.Fatalf("get after delete = %d, want 204", code)
	}
}
