package admin_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// Rules block publishing but not saving, and both the editor and the grid
// report the completeness per language.
func TestAPIFieldRulesAndCompleteness(t *testing.T) {
	handler, auth, db, state := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO languages (code, name, is_default, active) VALUES ('de', 'Deutsch', true, true), ('en', 'English', false, true)
		ON CONFLICT (code) DO UPDATE SET active = true`); err != nil {
		t.Fatal(err)
	}
	state.Objects.SetActiveLanguages(service.NewLanguageService(store.NewLanguages(db.Queries())))
	const api = "/admin/api/v1"
	cookies, token := loggedInAPISession(t, handler)
	call := func(method, path string, body any, want int) map[string]any {
		t.Helper()
		code, result := apiRequest(t, handler, cookies, method, api+path, token, body)
		if code != want {
			t.Fatalf("%s %s = %d, want %d: %v", method, path, code, want, result)
		}
		return apiMap(t, result)
	}

	definition := func(pattern string) map[string]any {
		return map[string]any{"fields": []any{
			map[string]any{"name": "title", "type": "input", "required": true, "localized": true},
			map[string]any{"name": "sku", "type": "input", "pattern": pattern, "completeness": true},
			map[string]any{"name": "price", "type": "number", "min": 1},
		}}
	}
	call(http.MethodPost, "/classes", map[string]any{"name": "Rated", "definition": definition("[")}, http.StatusBadRequest)
	call(http.MethodPost, "/classes", map[string]any{"name": "Rated", "definition": definition("[A-Z]{2}-[0-9]+")}, http.StatusCreated)

	created := call(http.MethodPost, "/objects", map[string]any{"type": "object", "key": "tent", "class": "Rated",
		"data": map[string]any{"title": map[string]any{"de": "Zelt"}, "sku": "wrong", "price": 0}}, http.StatusCreated)
	path := fmt.Sprintf("/objects/%v", created["id"])

	entry := func(index int) map[string]any {
		t.Helper()
		list, _ := call(http.MethodGet, path, nil, http.StatusOK)["completeness"].([]any)
		if len(list) != 2 {
			t.Fatalf("completeness = %v", list)
		}
		return apiMap(t, list[index])
	}
	if de := entry(0); de["language"] != "de" || fmt.Sprint(de["percent"], de["invalid"], de["missing"]) != "50 [sku] []" {
		t.Fatalf("german = %v", de)
	}
	if en := entry(1); fmt.Sprint(en["percent"], en["invalid"], en["missing"]) != "0 [sku] [title]" {
		t.Fatalf("english = %v", en)
	}

	publish := map[string]any{"base_version": 1}
	refused := call(http.MethodPost, path+"/publish", publish, http.StatusBadRequest)
	if text := fmt.Sprint(refused["error"]); !strings.Contains(text, "sku:[pattern]") || !strings.Contains(text, "price:[min]") {
		t.Fatalf("refused = %v", refused)
	}

	grid := call(http.MethodGet, "/objects/grid?class=rated", nil, http.StatusOK)
	row := apiMap(t, grid["items"].([]any)[0])
	if percent := apiMap(t, row["completeness"]); fmt.Sprint(percent["de"], percent["en"]) != "50 0" {
		t.Fatalf("grid = %v", row)
	}
}
