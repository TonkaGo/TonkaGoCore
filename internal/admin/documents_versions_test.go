package admin_test

// Document versions: save/publish versions list and restore into the
// working draft (DB-backed API tests).

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/admin"
	"github.com/tonkago/tonkago/internal/core/versioning"
	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/store"
)

func TestAPIDocumentVersions(t *testing.T) {
	// testHandler builds an empty template engine; the version
	// preview renders real HTML, so rebuild the handler with the
	// shipped templates like the multisite tests do.
	_, auth, db, state := testState(t)
	templates, err := render.LoadTemplateEngine(os.DirFS("../../templates"), "")
	if err != nil {
		t.Fatal(err)
	}
	handler := admin.Router(state, render.NewThemeResolverFromEngine(templates))
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// Create a page document (the default site from migration 0013).
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{"parent_id": 1, 
		"site_id": 1, "key": "home", "type": "document", "template": "site/documents/default.html",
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

	// --- version preview + publish-version (editor-style) ---
	previewVersion := func(number int) (int, string) {
		request := httptest.NewRequest(http.MethodGet, idPath+"/versions/"+itoa(number)+"/preview", nil)
		request.Header.Set("Cookie", cookies)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder.Code, recorder.Body.String()
	}
	// Version 1 renders its own snapshot ("Version eins"), not the
	// live state ("Version zwei").
	code1, html1 := previewVersion(1)
	if code1 != http.StatusOK || !strings.Contains(html1, "Version eins") {
		t.Fatalf("version 1 preview = %d: %s", code1, html1)
	}
	if strings.Contains(html1, "Version zwei") {
		t.Fatalf("version 1 preview shows live content: %s", html1)
	}
	code2, html2 := previewVersion(2)
	if code2 != http.StatusOK || !strings.Contains(html2, "Version zwei") {
		t.Fatalf("version 2 preview = %d: %s", code2, html2)
	}
	// Missing version is an HTML error page, never a silent fallback
	// and never the JSON envelope inside the iframe.
	code99, body99 := previewVersion(99)
	if code99 != http.StatusNotFound {
		t.Fatalf("missing version preview = %d, want 404", code99)
	}
	if !strings.Contains(body99, "Nicht gefunden.") || !strings.Contains(body99, "<html") || strings.Contains(body99, `"code"`) {
		t.Fatalf("missing version preview body = %q, want HTML error page", body99)
	}
	// A malformed snapshot errors instead of rendering live content.
	if _, err := store.NewVersions(db.Queries()).Insert(db.Ctx, versioning.Version{
		ElementType: "document", ElementID: int64(documentID), Number: 90,
		Kind: versioning.KindSave, SchemaVersion: versioning.SchemaVersion,
		ContentHash: "broken", Snapshot: []byte(`{"editables":"kaputt"}`),
	}); err != nil {
		t.Fatalf("insert broken version: %v", err)
	}
	codeBroken, brokenBody := previewVersion(90)
	if codeBroken == http.StatusOK || strings.Contains(brokenBody, "Version zwei") {
		t.Fatalf("broken version preview = %d: %s", codeBroken, brokenBody)
	}
	if !strings.Contains(brokenBody, "<html") || strings.Contains(brokenBody, `"code"`) {
		t.Fatalf("broken version preview body = %q, want HTML error page", brokenBody)
	}
	// Garbage path values also answer HTML, not JSON.
	request := httptest.NewRequest(http.MethodGet, idPath+"/versions/abc/preview", nil)
	request.Header.Set("Cookie", cookies)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound || !strings.Contains(recorder.Body.String(), "<html") || strings.Contains(recorder.Body.String(), `"code"`) {
		t.Fatalf("garbage version preview = %d: %s", recorder.Code, recorder.Body.String())
	}
	// Unauthenticated preview requests answer HTML too (the iframe
	// must never receive the JSON envelope).
	request = httptest.NewRequest(http.MethodGet, idPath+"/versions/1/preview", nil)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "<html") || strings.Contains(recorder.Body.String(), `"code"`) {
		t.Fatalf("unauthenticated version preview = %d: %s", recorder.Code, recorder.Body.String())
	}

	// Publish version 1 directly: it becomes live.
	code, published = apiRequest(t, handler, cookies, http.MethodPost, idPath+"/versions/1/publish", token, nil)
	if code != http.StatusOK {
		t.Fatalf("publish version = %d, %v", code, published)
	}
	code, detail = apiRequest(t, handler, cookies, http.MethodGet, idPath, "", nil)
	if code != http.StatusOK {
		t.Fatalf("detail after publish-version = %d", code)
	}
	liveEditables := apiMap(t, detail)["editables"].([]any)
	found := false
	for _, editable := range liveEditables {
		entry := editable.(map[string]any)
		if entry["name"] == "headline" {
			data := entry["data"].(map[string]any)
			if data["text"] == "Version eins" {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("live editables after publish-version = %v", liveEditables)
	}
	// Publishing a missing version is a 404.
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, idPath+"/versions/99/publish", token, nil)
	if code != http.StatusNotFound {
		t.Fatalf("publish missing version = %d, want 404", code)
	}
}
