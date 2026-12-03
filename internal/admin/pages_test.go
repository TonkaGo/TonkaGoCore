package admin_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/patina-cms/patina/internal/core"
	"github.com/patina-cms/patina/internal/service"
	"github.com/patina-cms/patina/internal/store"
	"github.com/patina-cms/patina/internal/store/dbtest"
)

// loggedInHandler performs the login flow against the handler and returns
// it together with the session cookie.
func loggedInHandler(t *testing.T) (http.Handler, string, *dbtest.DB) {
	t.Helper()
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "s3cret-password", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/login", nil))
	sessionCookie := cookieFrom(t, recorder.Result())
	csrf := extractCSRF(t, recorder.Body.String())

	form := url.Values{}
	form.Set("username", "admin")
	form.Set("password", "s3cret-password")
	form.Set("csrf_token", csrf)
	request := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Cookie", sessionCookie)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("login status = %d", recorder.Code)
	}
	if refreshed := recorder.Result().Cookies(); len(refreshed) > 0 {
		sessionCookie = fmt.Sprintf("%s=%s", refreshed[0].Name, refreshed[0].Value)
	}
	return handler, sessionCookie, db
}

func postForm(t *testing.T, handler http.Handler, cookie, target string, values url.Values) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, target, strings.NewReader(values.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Cookie", cookie)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func get(t *testing.T, handler http.Handler, cookie, target string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, target, nil)
	request.Header.Set("Cookie", cookie)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestClassesPageLifecycle(t *testing.T) {
	handler, cookie, _ := loggedInHandler(t)
	csrf := pageCSRF(t, handler, cookie, "/admin/classes")

	definition := `{"fields": [{"name": "title", "type": "input", "required": true, "localized": true}, {"name": "date", "type": "date", "required": true}]}`
	recorder := postForm(t, handler, cookie, "/admin/classes", url.Values{
		"csrf_token": {csrf},
		"name":       {"NewsArticle"},
		"definition": {definition},
	})
	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("create class status = %d, body %s", recorder.Code, recorder.Body.String())
	}

	page := get(t, handler, cookie, "/admin/classes")
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "NewsArticle") {
		t.Fatalf("class list = %d, %s", page.Code, page.Body.String())
	}

	// The class editor shows the fields.
	detail := get(t, handler, cookie, "/admin/classes/1")
	if detail.Code != http.StatusOK || !strings.Contains(detail.Body.String(), "title") {
		t.Fatalf("class detail = %d", detail.Code)
	}

	// An invalid definition keeps the user on the page with a message.
	csrf = pageCSRF(t, handler, cookie, "/admin/classes/1")
	bad := postForm(t, handler, cookie, "/admin/classes/1", url.Values{
		"csrf_token": {csrf},
		"definition": {`{"fields": [{"name": "x", "type": "nosuchtype"}]}`},
	})
	if bad.Code != http.StatusSeeOther || !strings.Contains(bad.Header().Get("Location"), "error=") {
		t.Fatalf("invalid update = %d, %s", bad.Code, bad.Header().Get("Location"))
	}
}

// pageCSRF extracts the CSRF token of a GET page.
func pageCSRF(t *testing.T, handler http.Handler, cookie, target string) string {
	t.Helper()
	page := get(t, handler, cookie, target)
	if page.Code != http.StatusOK {
		t.Fatalf("page %s = %d, body %s", target, page.Code, page.Body.String())
	}
	body := page.Body.String()
	if !strings.Contains(body, `name="csrf_token"`) {
		if f, err := os.Create("/tmp/objects-body.html"); err == nil {
			_, _ = f.WriteString(body)
			_ = f.Close()
		}
		t.Fatalf("page %s has no csrf field", target)
	}
	return extractCSRF(t, body)
}

func TestObjectsPageLifecycle(t *testing.T) {
	handler, cookie, db := loggedInHandler(t)
	ctx := db.Ctx

	// Seed a class through the service (the classes page test covers the
	// form path).
	classes := service.NewClassService(store.NewObjectClasses(db.Queries()))
	access := core.UserAccess{IsAdmin: true}
	if _, err := classes.Create(ctx, access, "NewsArticle", json.RawMessage(`{
		"fields": [
			{"name": "title", "type": "input", "required": true, "localized": true},
			{"name": "date", "type": "date", "required": true}
		]
	}`)); err != nil {
		t.Fatalf("seed class: %v", err)
	}

	csrf := pageCSRF(t, handler, cookie, "/admin/objects")

	// Create a folder.
	recorder := postForm(t, handler, cookie, "/admin/objects", url.Values{
		"csrf_token": {csrf},
		"kind":       {"folder"},
		"key":        {"news"},
		"parent_id":  {""},
		"class":      {""},
	})
	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("create folder = %d, %s", recorder.Code, recorder.Body.String())
	}

	// Create an object below the folder.
	csrf = pageCSRF(t, handler, cookie, "/admin/objects")
	recorder = postForm(t, handler, cookie, "/admin/objects", url.Values{
		"csrf_token": {csrf},
		"kind":       {"object"},
		"key":        {"hallo"},
		"parent_id":  {"1"},
		"class":      {"NewsArticle"},
		"data":       {`{"title": {"de": "Hallo"}, "date": "2026-12-03"}`},
	})
	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("create object = %d, %s", recorder.Code, recorder.Body.String())
	}

	// The tree page lists both nodes.
	page := get(t, handler, cookie, "/admin/objects")
	if !strings.Contains(page.Body.String(), "/news/hallo") {
		t.Fatalf("tree page = %s", page.Body.String())
	}

	// The object page shows the form and the first version.
	detail := get(t, handler, cookie, "/admin/objects/2")
	if detail.Code != http.StatusOK || !strings.Contains(detail.Body.String(), "NewsArticle") {
		t.Fatalf("object page = %d", detail.Code)
	}

	// Save via the form creates a new version.
	csrf = pageCSRF(t, handler, cookie, "/admin/objects/2")
	recorder = postForm(t, handler, cookie, "/admin/objects/2/save", url.Values{
		"csrf_token":   {csrf},
		"base_version": {"1"},
		"data":         {`{"title": {"de": "Hallo v2"}, "date": "2026-12-03"}`},
	})
	if recorder.Code != http.StatusSeeOther || !strings.Contains(recorder.Header().Get("Location"), "notice=") {
		t.Fatalf("save = %d, %s", recorder.Code, recorder.Header().Get("Location"))
	}

	// Publish via the form flips the status.
	csrf = pageCSRF(t, handler, cookie, "/admin/objects/2")
	recorder = postForm(t, handler, cookie, "/admin/objects/2/publish", url.Values{
		"csrf_token":   {csrf},
		"base_version": {"2"},
	})
	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("publish = %d, %s", recorder.Code, recorder.Body.String())
	}
	detail = get(t, handler, cookie, "/admin/objects/2")
	if !strings.Contains(detail.Body.String(), "veröffentlicht") {
		t.Fatalf("object page after publish = %s", detail.Body.String())
	}

	// A bad CSRF token is rejected.
	recorder = postForm(t, handler, cookie, "/admin/objects/2/save", url.Values{
		"csrf_token":   {"wrong"},
		"base_version": {"3"},
		"data":         {`{}`},
	})
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("bad csrf = %d, want 403", recorder.Code)
	}
}
