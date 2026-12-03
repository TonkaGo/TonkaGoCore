package admin_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/alexedwards/scs/pgxstore"

	"github.com/patina-cms/patina/internal/admin"
	"github.com/patina-cms/patina/internal/render"
	"github.com/patina-cms/patina/internal/service"
	"github.com/patina-cms/patina/internal/store"
	"github.com/patina-cms/patina/internal/store/dbtest"
)

func testHandler(t *testing.T) (http.Handler, *service.AuthService, *dbtest.DB) {
	t.Helper()
	db := dbtest.New(t)

	sessionStore := pgxstore.NewWithCleanupInterval(db.Pool, 0)
	t.Cleanup(sessionStore.StopCleanup)
	sessions := service.NewSessionManagerWithStore(sessionStore, false)

	config := service.Config{
		DatabaseURL:         db.URL,
		BindAddr:            "127.0.0.1:0",
		MaxConnections:      1,
		SessionSecret:       "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		CookieSecure:        false,
		DataDir:             "./data",
		BuiltinTemplatesDir: "../../templates",
		LogFilter:           "info",
	}
	templates, err := render.LoadTemplateEngine(os.DirFS("../../templates"), "./does-not-exist")
	if err != nil {
		t.Fatalf("load templates: %v", err)
	}
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	classes := service.NewClassService(store.NewObjectClasses(db.Queries()))
	objects := service.NewObjectService(store.NewObjects(db.Pool, db.Queries()), store.NewVersions(db.Queries()), store.NewObjectClasses(db.Queries()))
	state := service.NewAppState(config, db.Pool, auth, sessions, classes, objects)
	return admin.Router(state, templates), auth, db
}

func extractCSRF(t *testing.T, html string) string {
	t.Helper()
	const marker = `name="csrf_token" value="`
	start := strings.Index(html, marker)
	if start < 0 {
		t.Fatal("csrf field missing")
	}
	start += len(marker)
	end := strings.Index(html[start:], `"`)
	if end < 0 {
		t.Fatal("csrf field not closed")
	}
	return html[start : start+end]
}

func cookieFrom(t *testing.T, response *http.Response) string {
	t.Helper()
	cookies := response.Cookies()
	if len(cookies) == 0 {
		t.Fatal("session cookie missing")
	}
	cookie := cookies[0]
	return fmt.Sprintf("%s=%s", cookie.Name, cookie.Value)
}

func TestUnauthenticatedDashboardRedirects(t *testing.T) {
	handler, _, _ := testHandler(t)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin", nil))
	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", recorder.Code)
	}
	if location := recorder.Header().Get("Location"); location != "/admin/login" {
		t.Fatalf("location = %q", location)
	}
}

func TestLoginFormRendersCSRF(t *testing.T) {
	handler, _, _ := testHandler(t)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/login", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	body, err := io.ReadAll(recorder.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if !strings.Contains(string(body), `name="csrf_token"`) {
		t.Fatal("csrf field missing in login form")
	}
}

func TestLoginRejectsBadCSRF(t *testing.T) {
	handler, _, _ := testHandler(t)

	request := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(
		"username=alice&password=secret&csrf_token=wrong"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", recorder.Code)
	}
}

func TestFullLoginFlowReachesDashboard(t *testing.T) {
	handler, auth, db := testHandler(t)

	if _, err := auth.CreateUser(db.Ctx, "alice", "alice@example.com", "s3cret-password", "Alice", false); err != nil {
		t.Fatalf("create user: %v", err)
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/login", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	sessionCookie := cookieFrom(t, recorder.Result())
	body, err := io.ReadAll(recorder.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	csrf := extractCSRF(t, string(body))

	request := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(
		fmt.Sprintf("username=alice&password=s3cret-password&csrf_token=%s", csrf)))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Cookie", sessionCookie)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", recorder.Code)
	}
	if refreshed := recorder.Result().Cookies(); len(refreshed) > 0 {
		sessionCookie = fmt.Sprintf("%s=%s", refreshed[0].Name, refreshed[0].Value)
	}

	request = httptest.NewRequest(http.MethodGet, "/admin", nil)
	request.Header.Set("Cookie", sessionCookie)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	dashboard, err := io.ReadAll(recorder.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if !strings.Contains(string(dashboard), "Alice") {
		t.Fatal("dashboard must show the display name")
	}
}
