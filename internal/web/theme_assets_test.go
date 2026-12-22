package web_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
)

// /theme-assets serves only css/js files of TONKAGO_THEMES_DIR/site/assets.
func TestThemeAssets(t *testing.T) {
	themes := t.TempDir()
	assets := filepath.Join(themes, "site", "assets")
	if err := os.MkdirAll(assets, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"theme.css": "body{color:red}", "theme.js": "console.log(1)", "notes.txt": "no"} {
		if err := os.WriteFile(filepath.Join(assets, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(themes, "site", "layout.html"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	state := testState(t, "postgres://127.0.0.1:1/none")
	state.Config.ThemesDir = themes
	handler := web.Router(state, nil)

	for path, want := range map[string]string{
		"/theme-assets/theme.css": "text/css; charset=utf-8",
		"/theme-assets/theme.js":  "text/javascript; charset=utf-8",
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK || recorder.Header().Get("Content-Type") != want || recorder.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("%s = %d %v", path, recorder.Code, recorder.Header())
		}
	}
	for _, path := range []string{"/theme-assets/notes.txt", "/theme-assets/..%2Flayout.html", "/theme-assets/missing.css", "/theme-assets/Theme.css"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code == http.StatusOK {
			t.Fatalf("%s served: %q", path, recorder.Body.String())
		}
	}

	css, js := render.ThemeAssets(themes)
	if len(css) != 1 || !strings.HasPrefix(css[0], "/theme-assets/theme.css?v=") || len(js) != 1 || !strings.HasPrefix(js[0], "/theme-assets/theme.js?v=") {
		t.Fatalf("theme assets = %v %v", css, js)
	}
	if css, js := render.ThemeAssets(t.TempDir()); css != nil || js != nil {
		t.Fatalf("empty theme = %v %v", css, js)
	}
}
