package admin_test

import (
	"log/slog"
	"net/http"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/errorlog"
)

func TestErrorLogIsForAdministrators(t *testing.T) {
	handler, auth, db, state := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	state.ErrorLog = errorlog.New()
	stop := state.ErrorLog.Start(db.Pool)
	slog.New(state.ErrorLog.Handler()).Error("render failed", "document_id", 7)
	slog.New(state.ErrorLog.Handler()).Warn("API warning", "bundle", "delivery")
	slog.New(state.ErrorLog.Handler()).Error("API failure", "bundle", "delivery2")
	stop()
	const path = "/admin/api/v1/error-log"
	if code, _ := apiRequest(t, handler, "", http.MethodGet, path, "", nil); code != http.StatusUnauthorized {
		t.Errorf("anonymous = %d", code)
	}
	if _, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "Korrekt-Pferd-42-Batterie!", "Editor", false); err != nil {
		t.Fatal(err)
	}
	editor, _ := loginAs(t, handler, "editor", "Korrekt-Pferd-42-Batterie!")
	if code, _ := apiRequest(t, handler, editor, http.MethodGet, path, "", nil); code != http.StatusForbidden {
		t.Errorf("editor = %d", code)
	}
	admin, _ := loggedInAPISession(t, handler)
	code, body := apiRequest(t, handler, admin, http.MethodGet, path+"?level=error&search=render", "", nil)
	if entries, _ := apiMap(t, body)["errors"].([]any); code != http.StatusOK || len(entries) != 1 {
		t.Errorf("administrator = %d %v", code, body)
	}
	for query, want := range map[string]int{"": 3, "?origin=system": 1, "?origin=bundle:delivery": 1, "?origin=bundle:delivery&level=error": 0, "?origin=bundle:delivery2&search=failure": 1, "?limit=1": 1} {
		status, raw := apiRequest(t, handler, admin, http.MethodGet, path+query, "", nil)
		result := apiMap(t, raw)
		if status != 200 || len(result["errors"].([]any)) != want || len(result["bundles"].([]any)) != 2 {
			t.Errorf("origin %s: %v", query, raw)
		}
	}
	for _, query := range []string{"?origin=bundle:", "?origin=invalid", "?level=debug", "?from=yesterday", "?from=2026-12-02T00:00:00Z&until=2026-12-01T00:00:00Z"} {
		if code, _ := apiRequest(t, handler, admin, http.MethodGet, path+query, "", nil); code < 400 || code >= 500 {
			t.Errorf("%s = %d", query, code)
		}
	}
}
