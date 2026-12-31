package admin_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/editables"
)

func TestAPIBrickPreviewUsesTemplateAndRequiresSessionAndCSRF(t *testing.T) {
	handler, auth, db, state := testState(t)
	dir := t.TempDir()
	folder := filepath.Join(dir, "headline")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "brick.json"), []byte(`{"key":"headline","fields":[{"name":"title","type":"input"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "render.html"), []byte(`<h2>{{ .Doc.Editable.Input "title" }}</h2>`), 0o644); err != nil {
		t.Fatal(err)
	}
	registry, err := editables.LoadAreaBricks(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	state.Bricks = registry
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookie, token := loggedInAPISession(t, handler)
	var documentID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id,key,path,type,language) VALUES (1,'brick-preview','/brick-preview','document','de') RETURNING id`).Scan(&documentID); err != nil {
		t.Fatal(err)
	}
	path := "/admin/api/v1/documents/" + itoa(int(documentID)) + "/brick-preview"
	body := map[string]any{"type": "headline", "data": map[string]any{"title": "Vorhandener Text"}}
	if code, _ := apiRequest(t, handler, "", http.MethodPost, path, "", body); code != http.StatusForbidden {
		t.Fatalf("anonymous preview = %d", code)
	}
	if code, _ := apiRequest(t, handler, cookie, http.MethodPost, path, "", body); code != http.StatusForbidden {
		t.Fatalf("preview without CSRF = %d", code)
	}
	code, result := apiRequest(t, handler, cookie, http.MethodPost, path, token, body)
	html, _ := apiMap(t, result)["html"].(string)
	if code != http.StatusOK || !strings.Contains(html, `data-tonkago-editable="title"`) || !strings.Contains(html, "Vorhandener Text") {
		t.Fatalf("preview = %d: %s", code, html)
	}
	if code, _ := apiRequest(t, handler, cookie, http.MethodPost, path, token, map[string]any{"type": "missing"}); code != http.StatusNotFound {
		t.Fatalf("unknown brick = %d", code)
	}
}
