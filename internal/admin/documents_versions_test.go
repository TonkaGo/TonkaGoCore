package admin_test

// Document versions: save/publish versions list and restore into the
// working draft (DB-backed API tests).

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/tonkago/tonkago/internal/admin"
	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/web"
)

func TestAPIDocumentVersions(t *testing.T) {
	_, auth, db, state := testState(t)
	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/layout.html":        &fstest.MapFile{Data: []byte(`{{ template "content" . }}`)},
		"site/pages/default.html": &fstest.MapFile{Data: []byte(`{{ define "content" }}value={{ .Doc.Value "headline" }}{{ end }}`)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}

	handler := admin.Router(state, templates)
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
	if code, _ := apiRequest(t, handler, "", http.MethodGet, idPath+"?editables=working", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("anonymous working detail = %d", code)
	}

	// Save editables → save version 1.
	code, saved := apiRequest(t, handler, cookies, http.MethodPost, idPath+"/save", token, map[string]any{
		"editables": []map[string]any{
			{"name": "headline", "type": "input", "data": map[string]any{"text": "Version eins"}},
		},
	})
	if code != http.StatusOK || apiMap(t, saved)["version"].(float64) != 1 {
		t.Fatalf("save = %d, %v", code, saved)
	}
	code, working := apiRequest(t, handler, cookies, http.MethodGet, idPath+"?editables=working", "", nil)
	if code != http.StatusOK {
		t.Fatalf("working detail = %d, %v", code, working)
	}
	workingRows := apiMap(t, working)["editables"].([]any)
	if len(workingRows) != 1 || apiMap(t, workingRows[0])["type"] != "input" || apiMap(t, apiMap(t, workingRows[0])["data"])["text"] != "Version eins" {
		t.Fatalf("working editables = %v", workingRows)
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

	// The published read stays untouched; the editor reads the restored draft.
	code, detail := apiRequest(t, handler, cookies, http.MethodGet, idPath, "", nil)
	if code != http.StatusOK {
		t.Fatalf("detail = %d", code)
	}
	editables := apiMap(t, detail)["editables"].([]any)
	if len(editables) != 1 {
		t.Fatalf("live editables = %v", editables)
	}
	if apiMap(t, apiMap(t, editables[0])["data"])["text"] != "Version zwei" {
		t.Fatalf("live editables = %v", editables)
	}
	code, working = apiRequest(t, handler, cookies, http.MethodGet, idPath+"?editables=working", "", nil)
	if code != http.StatusOK {
		t.Fatalf("restored working detail = %d, %v", code, working)
	}
	workingRows = apiMap(t, working)["editables"].([]any)
	if len(workingRows) != 1 || apiMap(t, workingRows[0])["type"] != "input" || apiMap(t, apiMap(t, workingRows[0])["data"])["text"] != "Version eins" {
		t.Fatalf("restored working editables = %v", workingRows)
	}

	// A deliberately empty draft must not fall back to published content.
	code, saved = apiRequest(t, handler, cookies, http.MethodPost, idPath+"/save", token, map[string]any{"editables": []any{}})
	if code != http.StatusOK {
		t.Fatalf("save empty draft = %d, %v", code, saved)
	}
	code, working = apiRequest(t, handler, cookies, http.MethodGet, idPath+"?editables=working", "", nil)
	if code != http.StatusOK || len(apiMap(t, working)["editables"].([]any)) != 0 {
		t.Fatalf("empty working draft = %d, %v", code, working)
	}
	preview := httptest.NewRecorder()
	previewRequest := httptest.NewRequest(http.MethodGet, idPath+"/preview", nil)
	previewRequest.Header.Set("Cookie", cookies)
	handler.ServeHTTP(preview, previewRequest)
	if preview.Code != http.StatusOK || strings.Contains(preview.Body.String(), "Version zwei") {
		t.Fatalf("empty draft preview = %d, %q", preview.Code, preview.Body.String())
	}
	code, detail = apiRequest(t, handler, cookies, http.MethodGet, idPath, "", nil)
	if code != http.StatusOK || len(apiMap(t, detail)["editables"].([]any)) != 1 {
		t.Fatalf("published content after empty draft = %d, %v", code, detail)
	}

	if _, err := db.Pool.Exec(db.Ctx, `UPDATE versions SET schema_version = 1 WHERE element_type = 'document' AND element_id = $1 AND version_number = 1`, documentID); err != nil {
		t.Fatal(err)
	}
	code, body := apiRequest(t, handler, cookies, http.MethodPost, idPath+"/restore", token, map[string]any{"version": 1})
	if code != http.StatusBadRequest {
		t.Fatalf("restore untyped legacy version = %d, %v", code, body)
	}
	code, working = apiRequest(t, handler, cookies, http.MethodGet, idPath+"?editables=working", "", nil)
	if code != http.StatusOK || len(apiMap(t, working)["editables"].([]any)) != 0 {
		t.Fatalf("draft changed after rejected restore = %d, %v", code, working)
	}
	code, published = apiRequest(t, handler, cookies, http.MethodPost, idPath+"/publish", token, map[string]any{"editables": []any{}})
	if code != http.StatusOK {
		t.Fatalf("publish empty draft = %d, %v", code, published)
	}
	code, working = apiRequest(t, handler, cookies, http.MethodGet, idPath+"?editables=working", "", nil)
	if code != http.StatusOK || len(apiMap(t, working)["editables"].([]any)) != 0 {
		t.Fatalf("working detail after empty publish = %d, %v", code, working)
	}

	// Invalid version numbers are rejected.
	code, body = apiRequest(t, handler, cookies, http.MethodPost, idPath+"/restore", token, map[string]any{"version": 99})
	if code != http.StatusNotFound {
		t.Fatalf("restore missing = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodPost, idPath+"/restore", token, map[string]any{"version": 0})
	if code != http.StatusBadRequest {
		t.Fatalf("restore zero = %d, %v", code, body)
	}
}

func TestPublicDocumentCacheDisabled(t *testing.T) {
	_, auth, db, state := testState(t)
	state.Config.SSRCacheTTL = 0
	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/layout.html":        &fstest.MapFile{Data: []byte(`{{ template "content" . }}`)},
		"site/pages/default.html": &fstest.MapFile{Data: []byte(`{{ define "content" }}{{ .Doc.Value "headline" }}{{ end }}`)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	handler := admin.Router(state, templates)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "s3cret-password", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookie, token := loggedInAPISession(t, handler)
	code, created := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents", token,
		map[string]any{"site_id": 1, "key": "home", "type": "page"})
	if code != http.StatusCreated {
		t.Fatalf("create = %d, %v", code, created)
	}
	id := int(apiMap(t, created)["id"].(float64))
	code, body := apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/sites/1", token,
		map[string]any{"root_document_id": id, "domains": []string{"demo.example"}})
	if code != http.StatusOK {
		t.Fatalf("set root = %d, %v", code, body)
	}
	public := web.Router(state, templates)
	for _, value := range []string{"first", "second"} {
		code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents/"+itoa(id)+"/publish", token,
			map[string]any{"editables": []any{map[string]any{"name": "headline", "type": "input", "data": map[string]any{"text": value}}}})
		if code != http.StatusOK {
			t.Fatalf("publish = %d, %v", code, body)
		}
		recorder := httptest.NewRecorder()
		public.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://demo.example/", nil))
		if recorder.Code != http.StatusOK || recorder.Body.String() != value || recorder.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("public = %d, %q, cache %q", recorder.Code, recorder.Body.String(), recorder.Header().Get("Cache-Control"))
		}
	}
}
