package admin_test

// Plugin route hardening: session, CSRF on state-changing methods and
// manifest permissions (ARCHITECTURE.md §Erweiterbarkeit).

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// pluginGuardFixtures wires a router with one guarded plugin and three
// users: admin, editor (role with demo.manage) and plain (no roles).
func pluginGuardFixtures(t *testing.T) (http.Handler, string, string, string) {
	t.Helper()
	db := dbtest.New(t)
	handler := admin.Router(spaState(t, db, ""), nil,
		admin.PluginRegistration{
			Key:         "demo",
			Name:        "Demo",
			Version:     "1.0.0",
			Permissions: []string{"demo.manage"},
			Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, "demo-ok")
			}),
		},
	)
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	editor, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "Korrekt-Pferd-42-Batterie!", "Editor", false)
	if err != nil {
		t.Fatalf("create editor: %v", err)
	}
	if _, err := auth.CreateUser(db.Ctx, "plain", "plain@example.com", "Korrekt-Pferd-42-Batterie!", "Plain", false); err != nil {
		t.Fatalf("create plain: %v", err)
	}
	roles := store.NewRoles(db.Pool, db.Queries())
	role, err := roles.Create(db.Ctx, "Demo-Redaktion", "", nil)
	if err != nil {
		t.Fatalf("create role: %v", err)
	}
	if err := roles.SetPermissions(db.Ctx, role.ID, []string{"demo.manage"}); err != nil {
		t.Fatalf("set permissions: %v", err)
	}
	if err := roles.AssignUser(db.Ctx, editor.ID, role.ID); err != nil {
		t.Fatalf("assign role: %v", err)
	}
	adminCookie, adminCSRF := loginAs(t, handler, "admin", "Korrekt-Pferd-42-Batterie!")
	editorCookie, _ := loginAs(t, handler, "editor", "Korrekt-Pferd-42-Batterie!")
	plainCookie, _ := loginAs(t, handler, "plain", "Korrekt-Pferd-42-Batterie!")
	return handler, adminCookie, adminCSRF, editorCookie + "\x00" + plainCookie
}

func TestPluginRouteAllowsSessionWithoutCSRFOnGet(t *testing.T) {
	handler, adminCookie, _, _ := pluginGuardFixtures(t)
	request := httptest.NewRequest(http.MethodGet, "/admin/plugins/demo/index", nil)
	request.Header.Set("Cookie", adminCookie)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || recorder.Body.String() != "demo-ok" {
		t.Fatalf("GET = %d %q, want 200 demo-ok", recorder.Code, recorder.Body.String())
	}
}

func TestPluginRouteEnforcesCSRFOnPost(t *testing.T) {
	handler, adminCookie, adminCSRF, _ := pluginGuardFixtures(t)

	request := httptest.NewRequest(http.MethodPost, "/admin/plugins/demo/action", nil)
	request.Header.Set("Cookie", adminCookie)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("POST without CSRF = %d, want 403", recorder.Code)
	}

	request = httptest.NewRequest(http.MethodPost, "/admin/plugins/demo/action", nil)
	request.Header.Set("Cookie", adminCookie)
	request.Header.Set("X-CSRF-Token", adminCSRF)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || recorder.Body.String() != "demo-ok" {
		t.Fatalf("POST with CSRF = %d %q, want 200 demo-ok", recorder.Code, recorder.Body.String())
	}
}

func TestPluginRouteEnforcesManifestPermissions(t *testing.T) {
	handler, _, _, creds := pluginGuardFixtures(t)
	editorCookie, plainCookie, _ := strings.Cut(creds, "\x00")

	// The editor holds demo.manage via the role: allowed.
	request := httptest.NewRequest(http.MethodGet, "/admin/plugins/demo/index", nil)
	request.Header.Set("Cookie", editorCookie)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("editor GET = %d, want 200", recorder.Code)
	}

	// A user without the permission is refused.
	request = httptest.NewRequest(http.MethodGet, "/admin/plugins/demo/index", nil)
	request.Header.Set("Cookie", plainCookie)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("plain user GET = %d, want 403", recorder.Code)
	}
}
