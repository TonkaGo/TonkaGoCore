package web_test

// /brick-assets serves only declared css/js files of registered brick
// types from the bricks directory.

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/editables"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
)

func brickAssetFixtures(t *testing.T) (http.Handler, string) {
	t.Helper()
	bricksDir := t.TempDir()
	folder := filepath.Join(bricksDir, "banner")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "brick.json"),
		[]byte(`{"key":"banner","label":"Banner","css":["banner.css"],"fields":[{"name":"text","type":"input"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "render.html"), []byte(`<div>{{ .text }}</div>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "banner.css"), []byte(".banner{color:red}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "secret.txt"), []byte("no"), 0o644); err != nil {
		t.Fatal(err)
	}
	bricks, err := editables.LoadAreaBricks(bricksDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	state := testState(t, "postgres://127.0.0.1:1/none")
	state.Bricks = bricks
	state.Config.BricksDir = bricksDir
	return web.Router(state, nil), bricksDir
}

func TestBrickAssetServesDeclaredFiles(t *testing.T) {
	handler, _ := brickAssetFixtures(t)

	request := httptest.NewRequest(http.MethodGet, "/brick-assets/banner/banner.css", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	// Served in the brick cascade layer: unlayered site rules win.
	if got := recorder.Body.String(); got != "@layer tonkago-bricks {\n.banner{color:red}\n}\n" {
		t.Fatalf("body = %q", got)
	}
	if got := recorder.Header().Get("Content-Type"); got != "text/css; charset=utf-8" {
		t.Fatalf("content type = %q", got)
	}
	if got := recorder.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("nosniff header missing")
	}
}

func TestBrickAssetRefusesUndeclaredOrUnknown(t *testing.T) {
	handler, _ := brickAssetFixtures(t)

	for _, target := range []string{
		"/brick-assets/banner/secret.txt",  // not declared
		"/brick-assets/unknown/banner.css", // unregistered brick type
		"/brick-assets/banner/render.html", // not an asset file name
		"/brick-assets/banner/%2e%2e%2fbrick.json",
	} {
		request := httptest.NewRequest(http.MethodGet, target, nil)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("%s = %d, want 404", target, recorder.Code)
		}
	}
}
