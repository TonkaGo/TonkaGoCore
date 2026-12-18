package admin_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// Doubly-encoded data and a wrong type must not carry HTML past the
// sanitizer, and a restored version keeps the types of its editables.
func TestEditableTypesAndSanitizing(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{
		"parent_id": 1, "site_id": 1, "key": "typed", "type": "document"})
	if code != http.StatusCreated {
		t.Fatalf("create = %d, %v", code, created)
	}
	path := "/admin/api/v1/documents/" + itoa(int(apiMap(t, created)["id"].(float64)))
	const evil = `<p>ok</p><script>alert(1)</script>`
	text, _ := json.Marshal(map[string]any{"text": evil})
	area := map[string]any{"bricks": []map[string]any{{"id": "b", "type": "richtext", "data": map[string]any{"text": evil}}}}
	code, saved := apiRequest(t, handler, cookies, http.MethodPost, path+"/save", token, map[string]any{"editables": []map[string]any{
		{"name": "intro", "type": "wysiwyg", "data": string(text)},
		{"name": "untyped", "type": "", "data": map[string]any{"text": evil}},
		{"name": "title", "type": "input", "data": map[string]any{"text": "a & b"}},
		{"name": "areas:content", "type": "input", "data": area},
	}})
	if code != http.StatusOK {
		t.Fatalf("save = %d, %v", code, saved)
	}
	working := func() map[string]string {
		code, body := apiRequest(t, handler, cookies, http.MethodGet, path+"?editables=working", "", nil)
		if code != http.StatusOK {
			t.Fatalf("read = %d, %v", code, body)
		}
		encoded, _ := json.Marshal(body)
		if strings.Contains(string(encoded), "alert(1)") {
			t.Fatalf("script stored: %s", encoded)
		}
		types := map[string]string{}
		for _, row := range apiMap(t, body)["editables"].([]any) {
			editable := row.(map[string]any)
			types[editable["name"].(string)] = editable["type"].(string)
		}
		return types
	}
	before := working()

	// The next version drops the rows, so only the snapshot knows them.
	if code, body := apiRequest(t, handler, cookies, http.MethodPost, path+"/publish", token, map[string]any{"editables": []any{}}); code != http.StatusOK {
		t.Fatalf("publish = %d, %v", code, body)
	}
	if code, body := apiRequest(t, handler, cookies, http.MethodPost, path+"/restore", token, map[string]any{"version": 1}); code != http.StatusOK {
		t.Fatalf("restore = %d, %v", code, body)
	}
	after := working()
	if len(after) != 4 {
		t.Fatalf("restored rows = %v", after)
	}
	for name, kind := range before {
		if after[name] != kind {
			t.Fatalf("type of %s = %q, want %q", name, after[name], kind)
		}
	}
}
