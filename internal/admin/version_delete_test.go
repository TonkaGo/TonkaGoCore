package admin_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Versions can be deleted with the save right; the newest, the published,
// pinned and scheduled ones stay.
func TestAPIDeleteDocumentVersion(t *testing.T) {
	handler, auth, db, _ := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{
		"parent_id": 1, "site_id": 1, "key": "home", "type": "document", "template": "site/documents/default.html",
	})
	if code != http.StatusCreated {
		t.Fatalf("create document = %d, %v", code, created)
	}
	id := int(apiMap(t, created)["id"].(float64))
	path := "/admin/api/v1/documents/" + itoa(id)
	// 1 save, 2 publish, 3 to 6 save.
	for number, action := range []string{"save", "publish", "save", "save", "save", "save"} {
		code, body := apiRequest(t, handler, cookies, http.MethodPost, path+"/"+action, token, map[string]any{
			"editables": []map[string]any{{"name": "headline", "type": "input", "data": map[string]any{"text": "Version " + itoa(number+1)}}},
		})
		if code != http.StatusOK || apiMap(t, body)["version"].(float64) != float64(number+1) {
			t.Fatalf("%s %d = %d, %v", action, number+1, code, body)
		}
	}
	if _, err := db.Pool.Exec(db.Ctx, `UPDATE versions SET pinned = true WHERE element_type = 'document' AND element_id = $1 AND version_number = 3`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO element_schedules (element_kind, element_id, action, scheduled_at, version_number) VALUES ('document', $1, 'publish', now() + interval '1 day', 4)`, id); err != nil {
		t.Fatal(err)
	}

	remove := func(cookies, token string, number int) int {
		t.Helper()
		code, _ := apiRequest(t, handler, cookies, http.MethodDelete, path+"/versions/"+itoa(number), token, nil)
		return code
	}
	for _, tt := range []struct {
		name   string
		number int
		want   int
	}{
		{"old save", 1, http.StatusNoContent}, {"already gone", 1, http.StatusNotFound},
		{"published", 2, http.StatusConflict}, {"pinned", 3, http.StatusConflict}, {"scheduled", 4, http.StatusConflict},
		{"newest", 6, http.StatusConflict}, {"unknown", 99, http.StatusNotFound},
	} {
		if code := remove(cookies, token, tt.number); code != tt.want {
			t.Errorf("%s: delete version %d = %d, want %d", tt.name, tt.number, code, tt.want)
		}
	}
	if code := remove(cookies, "", 5); code != http.StatusForbidden {
		t.Errorf("without CSRF token = %d", code)
	}

	// A user who may only view the document.
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users", token, map[string]any{
		"username": "viewer", "email": "viewer@example.com", "display_name": "Viewer",
		"password": "Korrekt-Pferd-42-Batterie!", "language": "de", "is_admin": false,
	})
	if code != http.StatusCreated {
		t.Fatalf("create viewer = %d", code)
	}
	code, role := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/roles", token, map[string]any{
		"name": "Viewer", "permissions": []string{},
		"workspaces": []map[string]any{{"element_type": "document", "path_prefix": "/", "can_list": true, "can_view": true}},
	})
	if code != http.StatusCreated {
		t.Fatalf("create role = %d, %v", code, role)
	}
	if code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users/2/roles/"+itoa(int(apiMap(t, role)["id"].(float64))), token, nil); code != http.StatusOK {
		t.Fatalf("assign role = %d", code)
	}
	viewerCookies, viewerToken := loginAs(t, handler, "viewer", "Korrekt-Pferd-42-Batterie!")
	if code := remove(viewerCookies, viewerToken, 5); code != http.StatusForbidden {
		t.Errorf("viewer deletes a version = %d", code)
	}
	if code := remove(cookies, token, 5); code != http.StatusNoContent {
		t.Errorf("delete version 5 = %d", code)
	}
	code, history := apiRequest(t, handler, cookies, http.MethodGet, path+"/versions", "", nil)
	if rows, _ := history.([]any); code != http.StatusOK || len(rows) != 4 {
		t.Errorf("history = %d, %v", code, history)
	}
}

func TestAPIDeleteObjectAndAssetVersion(t *testing.T) {
	handler, auth, db, _ := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)
	check := func(path string, number, want int) {
		t.Helper()
		if code, body := apiRequest(t, handler, cookies, http.MethodDelete, path+"/versions/"+itoa(number), token, nil); code != want {
			t.Errorf("%s version %d = %d, %v, want %d", path, number, code, body, want)
		}
	}

	code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/classes", token, map[string]any{
		"name": "Thing", "definition": map[string]any{"fields": []map[string]any{{"name": "title", "title": "Title", "type": "input"}}},
	})
	if code != http.StatusCreated {
		t.Fatalf("create class = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/objects", token, map[string]any{
		"key": "thing", "class": "Thing", "kind": "object", "data": map[string]any{"title": "Eins"},
	})
	if code != http.StatusCreated {
		t.Fatalf("create object = %d, %v", code, body)
	}
	path := "/admin/api/v1/objects/" + itoa(int(apiMap(t, body)["id"].(float64)))
	if code, body = apiRequest(t, handler, cookies, http.MethodPatch, path+"?base_version=1", token, map[string]any{"title": "Zwei"}); code != http.StatusOK {
		t.Fatalf("patch = %d, %v", code, body)
	}
	check(path, 2, http.StatusConflict)
	check(path, 1, http.StatusNoContent)
	check(path, 1, http.StatusNotFound)

	code, folder := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/assets", token, map[string]any{"kind": "folder", "filename": "files"})
	if code != http.StatusCreated {
		t.Fatalf("create folder = %d, %v", code, folder)
	}
	request := httptestRequest(t, http.MethodPost, "/admin/api/v1/assets/upload", cookies, token, "multipart/form-data; boundary=tonkagoboundary",
		multipartBody("note.txt", "text/plain", []byte("Hallo"), int(apiMap(t, folder)["id"].(float64))))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("upload = %d, %s", recorder.Code, recorder.Body.String())
	}
	path = "/admin/api/v1/assets/" + itoa(assetIDOf(recorder.Body.String()))
	if code, body = apiRequest(t, handler, cookies, http.MethodPut, path+"/metadata", token, map[string]any{"metadata": map[string]any{"title": "Notiz"}}); code != http.StatusOK {
		t.Fatalf("metadata = %d, %v", code, body)
	}
	check(path, 2, http.StatusConflict)
	code, history := apiRequest(t, handler, cookies, http.MethodGet, path+"/versions", "", nil)
	if rows, _ := history.([]any); code != http.StatusOK || len(rows) != 2 || apiMap(t, rows[0])["original"] != false || apiMap(t, rows[1])["original"] != true {
		t.Errorf("history = %d, %v", code, history)
	}
	// The original needs a confirmation.
	check(path, 1, http.StatusConflict)
	if code, body = apiRequest(t, handler, cookies, http.MethodDelete, path+"/versions/1?original=true", token, nil); code != http.StatusNoContent {
		t.Errorf("confirmed original = %d, %v", code, body)
	}
	check(path, 1, http.StatusNotFound)
	if code, _ = apiRequest(t, handler, cookies, http.MethodGet, path, "", nil); code != http.StatusOK {
		t.Errorf("asset after the delete = %d", code)
	}
}
