package admin_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/cache"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
)

func TestExtensionsReloadPicksUpTemplatesFromDisk(t *testing.T) {
	_, auth, db, state := testState(t)
	themeDir := t.TempDir()
	write := func(name, content string) {
		path := filepath.Join(themeDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("site/layout.html", `{{ template "content" . }}`)
	write("site/documents/default.html", `{{ define "content" }}ok{{ end }}`)
	bricksDir := filepath.Join(themeDir, "bricks")
	editablesDir := filepath.Join(themeDir, "editables")
	for _, dir := range []string{bricksDir, editablesDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	state.Config.BricksDir = bricksDir
	state.Config.EditablesDir = editablesDir
	state.Cache = cache.NewMemory()
	themes := render.NewThemeResolver(nil, themeDir)
	handler := http.NewServeMux()
	handler.Handle("/admin/", admin.Router(state, themes))
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookie, token := loggedInAPISession(t, handler)

	post := func(path string) (int, map[string]any) {
		code, body := apiRequest(t, handler, cookie, http.MethodPost, path, token, map[string]any{})
		return code, apiMap(t, body)
	}
	code, body := post("/admin/api/v1/extensions/reload")
	if code != http.StatusOK || body["templates"] != float64(1) {
		t.Fatalf("reload = %d (%v), want templates=1", code, body)
	}

	// A new template file appears after a reload, without a restart.
	write("site/documents/extra.html", `{{ define "content" }}extra{{ end }}`)
	code, body = post("/admin/api/v1/extensions/reload")
	if code != http.StatusOK || body["templates"] != float64(2) {
		t.Fatalf("reload after add = %d (%v), want templates=2", code, body)
	}

	// The cache/clear endpoint reloads templates as well.
	write("site/documents/third.html", `{{ define "content" }}third{{ end }}`)
	code, _ = post("/admin/api/v1/cache/clear")
	if code != http.StatusOK {
		t.Fatalf("cache clear = %d, want 200", code)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/api/v1/document-templates", nil)
	req.Header.Set("Cookie", cookie)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "site/documents/third.html") {
		t.Fatalf("templates after cache clear = %d (%s), want third listed", rec.Code, rec.Body.String())
	}
}
