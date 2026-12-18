package admin_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// The editor continues from the saved draft: without it a reopened page
// shows the published state and the next save drops the draft.
func TestDocumentWorkingEditables(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	var id int64
	if err := db.Pool.QueryRow(db.Ctx,
		`INSERT INTO documents (site_id,key,path,type) VALUES (1,'working','/working','document') RETURNING id`).Scan(&id); err != nil {
		t.Fatalf("create document: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)
	path := fmt.Sprintf("/admin/api/v1/documents/%d", id)
	write := func(action, text string) {
		t.Helper()
		code, body := apiRequest(t, handler, cookies, http.MethodPost, path+"/"+action, token, map[string]any{
			"editables": []map[string]any{{"name": "headline", "type": "input", "data": map[string]any{"text": text}}},
		})
		if code != http.StatusOK {
			t.Fatalf("%s = %d, %v", action, code, body)
		}
	}
	expect := func(query, want string) {
		t.Helper()
		code, body := apiRequest(t, handler, cookies, http.MethodGet, path+query, "", nil)
		if code != http.StatusOK {
			t.Fatalf("get = %d, %v", code, body)
		}
		rows, _ := json.Marshal(apiMap(t, body)["editables"])
		if want == "" && string(rows) != "[]" || !strings.Contains(string(rows), want) {
			t.Errorf("GET %q editables = %s, want %q", query, rows, want)
		}
	}
	write("save", "Entwurf 1")
	expect("?editables=working", "Entwurf 1")
	expect("", "")
	write("publish", "Live")
	expect("?editables=working", "Live")
	write("save", "Entwurf 2")
	expect("?editables=working", "Entwurf 2")
	expect("", "Live")
}
