package admin_test

import (
	"fmt"
	"net/http"
	"testing"
)

// The settings form sends back everything it loaded: a field missing in
// the response would be emptied by the next save.
func TestDocumentSettingsRoundtrip(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	insert := func(key, documentType string) string {
		t.Helper()
		var id int64
		if err := db.Pool.QueryRow(db.Ctx,
			`INSERT INTO documents (site_id,key,path,type) VALUES (1,$1,'/'||$1,$2) RETURNING id`, key, documentType).Scan(&id); err != nil {
			t.Fatalf("create document: %v", err)
		}
		return fmt.Sprintf("/admin/api/v1/documents/%d", id)
	}
	cookies, token := loggedInAPISession(t, handler)
	check := func(path string, settings map[string]any) {
		t.Helper()
		code, body := apiRequest(t, handler, cookies, http.MethodPut, path+"/settings", token, settings)
		if code != http.StatusOK {
			t.Fatalf("save = %d, %v", code, body)
		}
		saved := apiMap(t, body)
		code, body = apiRequest(t, handler, cookies, http.MethodGet, path+"?editables=working", "", nil)
		if code != http.StatusOK {
			t.Fatalf("get = %d, %v", code, body)
		}
		loaded := apiMap(t, body)
		for name, want := range settings {
			if fmt.Sprint(saved[name]) != fmt.Sprint(want) || fmt.Sprint(loaded[name]) != fmt.Sprint(want) {
				t.Errorf("%s: saved %v, loaded %v, want %v", name, saved[name], loaded[name], want)
			}
		}
	}
	check(insert("settings", "document"), map[string]any{
		"language": "de", "static_enabled": true, "static_lifetime_minutes": 5,
		"seo_title": "Titel", "seo_description": "Beschreibung", "seo_canonical": "https://example.com/a", "seo_robots": "noindex",
		"nav_name": "Name", "nav_title": "Navigationstitel", "nav_hidden": true,
	})
	check(insert("mail", "email"), map[string]any{
		"language": "de", "email_subject": "Betreff", "email_from": "a@example.com", "email_to": "b@example.com",
		"email_reply_to": "c@example.com", "email_cc": "d@example.com", "email_bcc": "e@example.com",
	})
	check(insert("link", "link"), map[string]any{"language": "de", "link_target": "https://example.com"})
}
