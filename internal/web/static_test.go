package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func testStateWithStatic(t *testing.T) (*service.AppState, string) {
	t.Helper()
	state := &service.AppState{}
	staticDir := t.TempDir()
	state.Config.DataDir = staticDir
	return state, staticDir
}

func TestLayoutAssetsResolveManifestEntries(t *testing.T) {
	state, dataDir := testStateWithStatic(t)
	staticDir := filepath.Join(dataDir, "static")
	if err := os.MkdirAll(staticDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"default/main.js":{"file":"assets/main-abc.js","css":["assets/main-abc.css"]},"other/main.js":{"file":"assets/other-def.js","css":[]}}`
	if err := os.WriteFile(filepath.Join(staticDir, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	manifestCache.entries = map[string]map[string]manifestEntry{}
	manifestCache.modTime = map[string]time.Time{}
	renderer := &SiteRenderer{State: state}
	lookup := renderer.layoutAssets("default")

	css, js := lookup("main")
	if len(css) != 1 || css[0] != "/static/assets/main-abc.css" || js != "/static/assets/main-abc.js" {
		t.Fatalf("lookup main = %v, %q", css, js)
	}
	// Another site key falls back to the default layout.
	lookupOther := renderer.layoutAssets("unknown-key")
	css, js = lookupOther("main")
	if len(css) != 1 || js != "/static/assets/main-abc.js" {
		t.Fatalf("fallback lookup = %v, %q", css, js)
	}
	// Unknown entry renders nothing.
	if css, js = lookup("missing"); css != nil || js != "" {
		t.Fatalf("unknown entry = %v, %q", css, js)
	}

	// The view renders the tags from the lookup.
	view := render.NewDocumentView(context.TODO(), nil, nil, nil, nil, false, nil)
	view.SetLayoutAssets(lookup)
	if styles := string(view.LayoutStyles("main")); styles != `<link rel="stylesheet" href="/static/assets/main-abc.css">` {
		t.Fatalf("LayoutStyles = %q", styles)
	}
	if scripts := string(view.LayoutScripts("main")); scripts != `<script type="module" src="/static/assets/main-abc.js"></script>` {
		t.Fatalf("LayoutScripts = %q", scripts)
	}
}

func TestStaticFilesServesAndGuards(t *testing.T) {
	state, dataDir := testStateWithStatic(t)
	staticDir := filepath.Join(dataDir, "static")
	if err := os.MkdirAll(filepath.Join(staticDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "assets", "main-abc.css"), []byte("body{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	handler := Router(state, nil)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/static/assets/main-abc.css", nil))
	if recorder.Code != http.StatusOK || recorder.Header().Get("Content-Type") != "text/css; charset=utf-8" {
		t.Fatalf("static css = %d %v", recorder.Code, recorder.Header())
	}
	if recorder.Header().Get("Cache-Control") == "" {
		t.Fatalf("cache header missing")
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/static/../etc/passwd", nil))
	if recorder.Code == http.StatusOK {
		t.Fatalf("traversal served: %d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/static/missing.css", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("missing file = %d", recorder.Code)
	}
}
