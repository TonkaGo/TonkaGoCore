package admin_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// apiError is the parsed error envelope.
type apiError struct {
	Error struct {
		Code    string              `json:"code"`
		Message string              `json:"message"`
		Fields  map[string][]string `json:"fields"`
	} `json:"error"`
}

// apiRequest performs a JSON request against the handler and returns the
// decoded body as any (object, array or nil for empty responses).
func apiRequest(t *testing.T, handler http.Handler, cookie, method, target, csrfToken string, body any) (int, any) {
	t.Helper()
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		payload = bytes.NewReader(encoded)
	}
	request := httptest.NewRequest(method, target, payload)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		request.Header.Set("Cookie", cookie)
	}
	if csrfToken != "" {
		request.Header.Set("X-CSRF-Token", csrfToken)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Body.Len() == 0 {
		return recorder.Code, nil
	}
	var parsed any
	if err := json.Unmarshal(recorder.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("response %s: %v", recorder.Body.String(), err)
	}
	return recorder.Code, parsed
}

// apiMap type-asserts a body into an object.
func apiMap(t *testing.T, body any) map[string]any {
	t.Helper()
	mapped, ok := body.(map[string]any)
	if !ok {
		t.Fatalf("expected object, got %v", body)
	}
	return mapped
}

// loggedInAPISession logs in against the seeded admin and captures both
// the session cookie and CSRF token from the response headers.
func loggedInAPISession(t *testing.T, handler http.Handler) (string, string) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/admin/api/v1/auth/login", strings.NewReader(
		`{"username":"admin","password":"Korrekt-Pferd-42-Batterie!"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("login = %d, %s", recorder.Code, recorder.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("login body: %v", err)
	}
	user, _ := body["user"].(map[string]any)
	if user == nil || user["is_admin"] != true {
		t.Fatalf("login user = %v", body)
	}
	token, _ := body["csrf_token"].(string)
	if token == "" {
		t.Fatal("csrf token missing")
	}
	cookies := responseCookies(t, recorder.Result())
	return cookies, token
}

func responseCookies(t *testing.T, response *http.Response) string {
	t.Helper()
	var pairs []string
	for _, cookie := range response.Cookies() {
		pairs = append(pairs, cookie.Name+"="+cookie.Value)
	}
	return strings.Join(pairs, "; ")
}

func TestOwnProfileAndPassword(t *testing.T) {
	handler, auth, db := testHandler(t)
	user, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "Korrekt-Pferd-42-Batterie!", "Editor", false)
	if err != nil {
		t.Fatal(err)
	}
	cookie, token := loginAs(t, handler, "editor", "Korrekt-Pferd-42-Batterie!")
	profile := map[string]any{"email": "new@example.com", "display_name": "New Name", "language": "en", "is_admin": true, "active": false}
	if code, _ := apiRequest(t, handler, "", http.MethodPut, "/admin/api/v1/auth/me", "", profile); code != http.StatusForbidden {
		t.Fatalf("anonymous profile = %d", code)
	}
	if code, _ := apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/auth/me", "", profile); code != http.StatusForbidden {
		t.Fatalf("profile without CSRF = %d", code)
	}
	if code, _ := apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/auth/me", token,
		map[string]any{"email": "invalid", "display_name": "Name", "language": "de"}); code != http.StatusBadRequest {
		t.Fatalf("invalid profile = %d", code)
	}
	if code, _ := apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/auth/me", token, profile); code != http.StatusOK {
		t.Fatalf("update own profile = %d", code)
	}
	updated, err := auth.FindUser(db.Ctx, user.ID)
	if err != nil || updated == nil || updated.DisplayName != "New Name" || !updated.Active || updated.IsAdmin {
		t.Fatalf("updated user = %+v, %v", updated, err)
	}
	if code, _ := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/auth/me/password", token,
		map[string]any{"current_password": "wrong", "new_password": "Korrekt-Pferd-42-Batterie!"}); code != http.StatusBadRequest {
		t.Fatalf("wrong current password = %d", code)
	}
	if code, _ := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/auth/me/password", token,
		map[string]any{"current_password": "Korrekt-Pferd-42-Batterie!", "new_password": "short"}); code != http.StatusBadRequest {
		t.Fatalf("short password = %d", code)
	}
	request := httptest.NewRequest(http.MethodPost, "/admin/api/v1/auth/me/password",
		strings.NewReader(`{"current_password":"Korrekt-Pferd-42-Batterie!","new_password":"Neues-Pferd-22-Sicher!"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Cookie", cookie)
	request.Header.Set("X-CSRF-Token", token)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("change password = %d: %s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil || response.CSRFToken == "" || response.CSRFToken == token {
		t.Fatalf("rotated CSRF = %v", err)
	}
	newCookie := responseCookies(t, recorder.Result())
	if code, _ := apiRequest(t, handler, cookie, http.MethodGet, "/admin/api/v1/auth/me", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("old session = %d", code)
	}
	if code, _ := apiRequest(t, handler, newCookie, http.MethodPut, "/admin/api/v1/auth/me", token, profile); code != http.StatusForbidden {
		t.Fatalf("old CSRF = %d", code)
	}
	if code, _ := apiRequest(t, handler, newCookie, http.MethodPut, "/admin/api/v1/auth/me", response.CSRFToken, profile); code != http.StatusOK {
		t.Fatalf("new session = %d", code)
	}
	if _, err := auth.Login(db.Ctx, "editor", "Neues-Pferd-22-Sicher!"); err != nil {
		t.Fatalf("new password login: %v", err)
	}
	if _, err := auth.Login(db.Ctx, "editor", "Korrekt-Pferd-42-Batterie!"); !errors.Is(err, service.ErrInvalidCredentials) {
		t.Fatalf("old password login = %v", err)
	}
}

func TestAPILoginAndSession(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}

	// Wrong password → 401 with the generic envelope.
	code, body := apiRequest(t, handler, "", http.MethodPost, "/admin/api/v1/auth/login", "", map[string]any{
		"username": "admin",
		"password": "wrong",
	})
	if code != http.StatusUnauthorized {
		t.Fatalf("bad login = %d", code)
	}
	envelope := parseError(t, apiMap(t, body))
	if envelope.Error.Code != "invalid_credentials" {
		t.Fatalf("code = %q", envelope.Error.Code)
	}

	cookies, token := loggedInAPISession(t, handler)

	// auth/me returns the user and token.
	meCode, meBody := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/auth/me", "", nil)
	if meCode != http.StatusOK {
		t.Fatalf("me = %d", meCode)
	}
	user, _ := apiMap(t, meBody)["user"].(map[string]any)
	if user == nil || user["username"] != "admin" {
		t.Fatalf("me = %v", meBody)
	}

	// Mutations without CSRF fail.
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/classes", "", map[string]any{
		"name": "NewsArticle", "definition": map[string]any{},
	})
	if code != http.StatusForbidden {
		t.Fatalf("mutation without csrf = %d", code)
	}
	if parseError(t, apiMap(t, body)).Error.Code != "forbidden" {
		t.Fatalf("body = %v", body)
	}

	// Logout destroys the session.
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/auth/logout", token, nil)
	if code != http.StatusNoContent {
		t.Fatalf("logout = %d", code)
	}
	meCode, _ = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/auth/me", "", nil)
	if meCode != http.StatusUnauthorized {
		t.Fatalf("me after logout = %d, want 401", meCode)
	}
}

func TestLoginSessionIsolation(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	const base = "/admin/api/v1/auth/"
	first, firstToken := loggedInAPISession(t, handler)
	second, secondToken := loggedInAPISession(t, handler)
	if first == second || firstToken == secondToken {
		t.Fatal("independent logins must have distinct sessions and CSRF tokens")
	}
	for _, tc := range []struct {
		method, path, cookie, token string
		want                        int
	}{
		{"GET", "me/passkeys", "", "", http.StatusUnauthorized},
		{"POST", "logout", first, secondToken, http.StatusForbidden},
		{"GET", "me", first, "", http.StatusOK},
		{"POST", "logout", first, firstToken, http.StatusNoContent},
		{"GET", "me", first, "", http.StatusUnauthorized},
		{"GET", "me", second, "", http.StatusOK},
		{"POST", "logout", second, secondToken, http.StatusNoContent},
		{"GET", "me", second, "", http.StatusUnauthorized},
	} {
		if got, _ := apiRequest(t, handler, tc.cookie, tc.method, base+tc.path, tc.token, nil); got != tc.want {
			t.Fatalf("%s %s returned %d, want %d", tc.method, tc.path, got, tc.want)
		}
	}
}

func parseError(t *testing.T, body map[string]any) apiError {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("re-encode: %v", err)
	}
	var envelope apiError
	if err := json.Unmarshal(encoded, &envelope); err != nil {
		t.Fatalf("parse envelope: %v", err)
	}
	return envelope
}

func TestAPIClassesLifecycle(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	definition := map[string]any{
		"fields": []any{
			map[string]any{"name": "title", "type": "input", "required": true, "localized": true},
			map[string]any{"name": "date", "type": "date", "required": true},
		},
	}

	// Create.
	code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/classes", token, map[string]any{
		"name": "NewsArticle", "group_name": "Content", "definition": definition,
	})
	if code != http.StatusCreated {
		t.Fatalf("create = %d, %v", code, body)
	}
	createdClassID := int(apiMap(t, body)["id"].(float64))

	// List contains it.
	code, list := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/classes", "", nil)
	if code != http.StatusOK {
		t.Fatalf("list = %d", code)
	}
	items, _ := list.([]any)
	var classRow map[string]any
	for _, item := range items {
		if row, ok := item.(map[string]any); ok && row["key"] == "newsarticle" {
			classRow = row
			break
		}
	}
	if classRow == nil {
		t.Fatalf("list = %v", list)
	}
	if classRow["group_name"] != "Content" {
		t.Fatalf("created class group = %v", classRow)
	}

	// Invalid definition → 400 validation_failed.
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/classes", token, map[string]any{
		"name": "Broken", "definition": map[string]any{
			"fields": []any{map[string]any{"name": "x", "type": "nosuchtype"}},
		},
	})
	if code != http.StatusBadRequest || parseError(t, apiMap(t, body)).Error.Code != "validation_failed" {
		t.Fatalf("invalid create = %d, %v", code, body)
	}

	// Update without confirmation: dropping the date field is data loss
	// → 422 with the analysis.
	code, body = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/classes/"+itoa(createdClassID), token, map[string]any{
		"definition": map[string]any{
			"fields": []any{map[string]any{"name": "title", "type": "input"}},
		},
	})
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("data loss update = %d, %v", code, body)
	}
	envelope := parseError(t, apiMap(t, body))
	if envelope.Error.Code != "data_loss" {
		t.Fatalf("code = %q", envelope.Error.Code)
	}

	// Update with confirmation migrates and succeeds.
	code, body = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/classes/"+itoa(createdClassID), token, map[string]any{
		"definition": map[string]any{
			"fields": []any{map[string]any{"name": "title", "type": "input"}},
		},
		"confirm_data_loss": true,
	})
	if code != http.StatusOK {
		t.Fatalf("confirmed update = %d, %v", code, body)
	}

	// Class identity can be edited with the definition, including clearing
	// the optional group name.
	code, body = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/classes/"+itoa(createdClassID), token, map[string]any{
		"name":       "ArticleNews",
		"group_name": "",
		"definition": map[string]any{
			"fields": []any{map[string]any{"name": "title", "type": "input"}},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("identity update = %d, %v", code, body)
	}
	classBody, ok := body.(map[string]any)
	if !ok || classBody["name"] != "ArticleNews" || classBody["group_name"] != "" {
		t.Fatalf("updated class identity = %v", body)
	}

	// Delete an unused class.
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/classes/"+itoa(createdClassID), token, nil)
	if code != http.StatusNoContent {
		t.Fatalf("delete = %d", code)
	}
	code, _ = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/classes/"+itoa(createdClassID), "", nil)
	if code != http.StatusNotFound {
		t.Fatalf("get after delete = %d, want 404", code)
	}

	// Non-admin without the permission → 403.
	nonAdmin, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "Korrekt-Pferd-42-Batterie!", "Editor", false)
	if err != nil {
		t.Fatalf("create editor: %v", err)
	}
	editorCookies, editorToken := loginAs(t, handler, "editor", "Korrekt-Pferd-42-Batterie!")
	code, body = apiRequest(t, handler, editorCookies, http.MethodPost, "/admin/api/v1/classes", editorToken, map[string]any{
		"name": "Denied", "definition": map[string]any{},
	})
	if code != http.StatusForbidden || parseError(t, apiMap(t, body)).Error.Code != "forbidden" {
		t.Fatalf("denied create = %d, %v", code, body)
	}
	_ = nonAdmin
}

func loginAs(t *testing.T, handler http.Handler, username, password string) (string, string) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/admin/api/v1/auth/login", strings.NewReader(
		`{"username":"`+username+`","password":"`+password+`"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("login as %s = %d, %s", username, recorder.Code, recorder.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("body: %v", err)
	}
	token, _ := body["csrf_token"].(string)
	return responseCookies(t, recorder.Result()), token
}

func TestAPIObjectsLifecycle(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)
	ctx := db.Ctx
	access := core.UserAccess{IsAdmin: true}

	// Seed the class through the service.
	classes := service.NewClassService(store.NewObjectClasses(db.Queries()))
	if _, err := classes.Create(ctx, access, "newsarticle", "NewsArticle", []byte(`{
		"fields": [
			{"name": "title", "type": "input", "required": true, "localized": true},
			{"name": "date", "type": "date", "required": true}
		]
	}`)); err != nil {
		t.Fatalf("seed class: %v", err)
	}

	// Create a folder.
	code, folder := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/objects", token, map[string]any{
		"kind": "folder", "key": "news",
	})
	if code != http.StatusCreated {
		t.Fatalf("create folder = %d, %v", code, folder)
	}

	// Create an object below it.
	code, objectBody := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/objects", token, map[string]any{
		"kind": "object", "key": "hallo", "parent_id": 1, "class": "NewsArticle",
		"data": map[string]any{"title": map[string]any{"de": "Hallo"}, "date": "2026-12-03"},
	})
	if code != http.StatusCreated {
		t.Fatalf("create object = %d, %v", code, objectBody)
	}
	object := apiMap(t, objectBody)
	if object["path"] != "/news/hallo" || object["published"] != false {
		t.Fatalf("object = %v", object)
	}

	// Children listing.
	code, children := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/objects?parent_id=1", "", nil)
	if code != http.StatusOK {
		t.Fatalf("children = %d", code)
	}
	nodes, _ := children.([]any)
	if len(nodes) != 1 {
		t.Fatalf("children = %v", children)
	}

	// Detail includes class and versions.
	code, detailBody := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/objects/2", "", nil)
	if code != http.StatusOK {
		t.Fatalf("detail = %d", code)
	}
	detail := apiMap(t, detailBody)
	if detail["class_name"] != "NewsArticle" {
		t.Fatalf("detail = %v", detail)
	}
	versions, _ := detail["versions"].([]any)
	if len(versions) != 1 {
		t.Fatalf("versions = %v", detail["versions"])
	}

	// Save (v2), then publish (v3).
	code, savedBody := apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/objects/2", token, map[string]any{
		"data":         map[string]any{"title": map[string]any{"de": "Hallo v2"}, "date": "2026-12-03"},
		"base_version": 1,
	})
	if code != http.StatusOK {
		t.Fatalf("save = %d, %v", code, savedBody)
	}
	saved := apiMap(t, savedBody)
	if saved["version"] != float64(2) || saved["skipped_duplicate"] != false {
		t.Fatalf("save result = %v", saved)
	}
	code, publishedBody := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/objects/2/publish", token, map[string]any{
		"base_version": 2,
	})
	if code != http.StatusOK || apiMap(t, publishedBody)["version"] != float64(3) {
		t.Fatalf("publish = %d, %v", code, publishedBody)
	}

	// Stale base version → 409.
	code, body := apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/objects/2", token, map[string]any{
		"data":         map[string]any{"title": map[string]any{"de": "x"}, "date": "2026-12-03"},
		"base_version": 1,
	})
	if code != http.StatusConflict || parseError(t, apiMap(t, body)).Error.Code != "conflict" {
		t.Fatalf("stale save = %d, %v", code, body)
	}

	// Restore version 1 → new version 4.
	code, restoredBody := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/objects/2/restore", token, map[string]any{
		"number": 1,
	})
	if code != http.StatusOK || apiMap(t, restoredBody)["version"] != float64(4) {
		t.Fatalf("restore = %d, %v", code, restoredBody)
	}

	// Invalid data → 400 with field errors.
	code, body = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/objects/2", token, map[string]any{
		"data":         map[string]any{"date": "not-a-date"},
		"base_version": 4,
	})
	if code != http.StatusBadRequest {
		t.Fatalf("invalid save = %d, %v", code, body)
	}
	fields := parseError(t, apiMap(t, body)).Error.Fields
	if fields == nil {
		t.Fatalf("field errors missing: %v", body)
	}

	// Delete.
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/objects/2", token, nil)
	if code != http.StatusNoContent {
		t.Fatalf("delete = %d", code)
	}
	code, _ = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/objects/2", "", nil)
	if code != http.StatusNotFound {
		t.Fatalf("detail after delete = %d, want 404", code)
	}

	// Objects need an existing class.
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/objects", token, map[string]any{
		"kind": "object", "key": "x", "class": "Missing", "data": map[string]any{},
	})
	if code != http.StatusNotFound {
		t.Fatalf("unknown class = %d, %v", code, body)
	}

	// Search finds the folder and the object by term.
	code, result := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/search?q=news", "", nil)
	if code != http.StatusOK {
		t.Fatalf("search = %d", code)
	}
	resultMap := apiMap(t, result)
	objects, _ := resultMap["objects"].([]any)
	// The lifecycle deleted /news/hallo above; the folder survives.
	if len(objects) != 1 {
		t.Fatalf("search objects = %v", resultMap["objects"])
	}
	matched := apiMap(t, objects[0])
	if matched["path"] != "/news" {
		t.Fatalf("search result = %v", matched)
	}
	matchedClasses, _ := resultMap["classes"].([]any)
	articleClasses := make([]any, 0, len(matchedClasses))
	for _, matchedClass := range matchedClasses {
		if apiMap(t, matchedClass)["name"] == "NewsArticle" {
			articleClasses = append(articleClasses, matchedClass)
		}
	}
	if len(articleClasses) != 1 {
		t.Fatalf("search classes = %v", resultMap["classes"])
	}
	classMatch := apiMap(t, articleClasses[0])
	if classMatch["name"] != "NewsArticle" {
		t.Fatalf("search class = %v", classMatch)
	}

	// Field types list the registry as descriptors.
	code, types := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/fieldtypes", "", nil)
	if code != http.StatusOK {
		t.Fatalf("fieldtypes = %d", code)
	}
	list, _ := types.([]any)
	if len(list) < 12 {
		t.Fatalf("field types = %d", len(list))
	}
	inputDescriptor := map[string]any{}
	for _, item := range list {
		entry := apiMap(t, item)
		if entry["name"] == "input" {
			inputDescriptor = entry
		}
	}
	if inputDescriptor["label"] == "" || inputDescriptor["editor_kind"] != "text" {
		t.Fatalf("input descriptor = %v", inputDescriptor)
	}

	// Both endpoints require a session.
	code, _ = apiRequest(t, handler, "", http.MethodGet, "/admin/api/v1/search?q=x", "", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("anonymous search = %d, want 401", code)
	}
	code, _ = apiRequest(t, handler, "", http.MethodGet, "/admin/api/v1/fieldtypes", "", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("anonymous fieldtypes = %d, want 401", code)
	}
}
