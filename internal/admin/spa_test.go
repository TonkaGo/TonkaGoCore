package admin_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexedwards/scs/pgxstore"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestPluginRouteRequiresSession(t *testing.T) {
	db := dbtest.New(t)
	handler := admin.Router(spaState(t, db, ""), nil,
		admin.PluginRegistration{
			Key:     "shop",
			Name:    "Shop",
			Version: "1.0.0",
			Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, "shop")
			}),
		},
	)

	request := httptest.NewRequest(http.MethodGet, "/admin/plugins/shop/products", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusTemporaryRedirect {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusTemporaryRedirect)
	}
}

func TestPluginsAPIRequiresSession(t *testing.T) {
	db := dbtest.New(t)
	handler := admin.Router(spaState(t, db, ""), nil,
		admin.PluginRegistration{
			Key:     "shop",
			Name:    "Shop",
			Version: "1.0.0",
		},
	)

	request := httptest.NewRequest(http.MethodGet, "/admin/api/v1/plugins", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
	}
}

// spaState builds an app state with CORS origins and a dist directory.
func spaState(t *testing.T, db *dbtest.DB, distDir string) *service.AppState {
	t.Helper()
	config := service.Config{
		DatabaseURL:    db.URL,
		BindAddr:       "127.0.0.1:0",
		MaxConnections: 1,
		SessionSecret:  "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		CookieSecure:   false,
		DataDir:        t.TempDir(),
		AllowedOrigins: []string{"http://localhost:5173"},
		AdminDistDir:   distDir,
	}
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	classes := service.NewClassService(store.NewObjectClasses(db.Queries()))
	objects := service.NewObjectService(store.NewObjects(db.Pool, db.Queries()), store.NewVersions(db.Queries()), store.NewObjectClasses(db.Queries()))
	sessionStore := pgxstore.NewWithCleanupInterval(db.Pool, 0)
	t.Cleanup(sessionStore.StopCleanup)
	sessions := service.NewSessionManagerWithStore(sessionStore, false)
	return service.NewAppState(config, db.Pool, auth, sessions, classes, objects, nil, nil, nil, nil, nil, nil)
}

func TestCORSAllowsConfiguredOrigins(t *testing.T) {
	db := dbtest.New(t)
	handler := admin.Router(spaState(t, db, ""), nil)

	// Allowed origin gets the headers and passes through.
	request := httptest.NewRequest(http.MethodGet, "/admin/api/v1/classes", nil)
	request.Header.Set("Origin", "http://localhost:5173")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Fatalf("cors header = %v", recorder.Header())
	}
	if recorder.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatal("credentials must be allowed")
	}

	// Unknown origin is rejected.
	request = httptest.NewRequest(http.MethodGet, "/admin/api/v1/classes", nil)
	request.Header.Set("Origin", "https://evil.example.com")
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("unknown origin = %d, want 403", recorder.Code)
	}

	// Preflight answers 204 with the method and header allowance.
	request = httptest.NewRequest(http.MethodOptions, "/admin/api/v1/classes", nil)
	request.Header.Set("Origin", "http://localhost:5173")
	request.Header.Set("Access-Control-Request-Method", "POST")
	request.Header.Set("Access-Control-Request-Headers", "X-CSRF-Token")
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("preflight = %d, want 204", recorder.Code)
	}
	if recorder.Header().Get("Access-Control-Allow-Headers") != "Content-Type, X-CSRF-Token" {
		t.Fatalf("allow headers = %v", recorder.Header())
	}

	// Same-origin requests carry no Origin header and pass untouched.
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/api/v1/classes", nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("same origin = %d, want 401 without session", recorder.Code)
	}
}

func TestSPAServesDistWithHistoryFallback(t *testing.T) {
	db := dbtest.New(t)
	dist := t.TempDir()
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte("<html>studio</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dist, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "assets", "app.js"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatal(err)
	}
	handler := admin.Router(spaState(t, db, dist), nil)

	// Unknown /admin path serves index.html (client routing).
	request := httptest.NewRequest(http.MethodGet, "/admin/some/client/route", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || recorder.Body.String() != "<html>studio</html>" {
		t.Fatalf("fallback = %d, %s", recorder.Code, recorder.Body.String())
	}

	// Existing asset is served.
	request = httptest.NewRequest(http.MethodGet, "/admin/assets/app.js", nil)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || recorder.Body.String() != "console.log(1)" {
		t.Fatalf("asset = %d, %s", recorder.Code, recorder.Body.String())
	}

	// Path traversal is refused.
	request = httptest.NewRequest(http.MethodGet, "/admin/../go.mod", nil)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("traversal = %d, want 404", recorder.Code)
	}

	// Without a dist directory the handler explains itself.
	handler = admin.Router(spaState(t, db, ""), nil)
	request = httptest.NewRequest(http.MethodGet, "/admin/missing", nil)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotImplemented {
		t.Fatalf("missing dist = %d, want 501", recorder.Code)
	}
}

// The bundle stylesheet is revalidated, its font cached, and a studio
// build without it answers 404 instead of the shell (no DB needed).
func TestSPAServesPluginUIStylesheet(t *testing.T) {
	dist := t.TempDir()
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte("<html>studio</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	handler := admin.SPAHandler(dist)
	get := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		return recorder
	}

	for _, path := range []string{"/admin/plugin-ui.css", "/admin/plugin-ui/icons.woff2"} {
		if recorder := get(path); recorder.Code != http.StatusNotFound {
			t.Fatalf("missing %s = %d, want 404", path, recorder.Code)
		}
	}

	if err := os.WriteFile(filepath.Join(dist, "plugin-ui.css"), []byte(".plugin-page{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dist, "plugin-ui"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "plugin-ui", "icons.woff2"), []byte("font"), 0o644); err != nil {
		t.Fatal(err)
	}

	recorder := get("/admin/plugin-ui.css")
	if recorder.Code != http.StatusOK || recorder.Body.String() != ".plugin-page{}" {
		t.Fatalf("plugin-ui.css = %d, %q", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("plugin-ui.css Cache-Control = %q", got)
	}
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/css") {
		t.Fatalf("plugin-ui.css Content-Type = %q", got)
	}

	recorder = get("/admin/plugin-ui/icons.woff2")
	if recorder.Code != http.StatusOK || recorder.Header().Get("Cache-Control") != "public, max-age=86400" {
		t.Fatalf("plugin-ui font = %d, %v", recorder.Code, recorder.Header())
	}

	// Other unknown paths still fall back to the shell.
	if recorder := get("/admin/plugin-ui-route"); recorder.Code != http.StatusOK || recorder.Body.String() != "<html>studio</html>" {
		t.Fatalf("fallback = %d, %q", recorder.Code, recorder.Body.String())
	}
}
