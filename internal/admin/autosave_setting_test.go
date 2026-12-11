package admin_test

import (
	"net/http"
	"testing"
)

func TestDocumentAutosaveSetting(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)
	value := func() any {
		t.Helper()
		code, body := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/settings", "", nil)
		if code != http.StatusOK {
			t.Fatalf("settings = %d, %v", code, body)
		}
		for _, raw := range body.([]any) {
			entry := apiMap(t, raw)
			if entry["key"] == "documents.autosave_enabled" {
				return entry["value"]
			}
		}
		t.Fatal("autosave setting missing")
		return nil
	}
	if got := value(); got != true {
		t.Fatalf("default = %v, want true", got)
	}
	code, body := apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/settings/documents.autosave_enabled", token, map[string]any{"value": false})
	if code != http.StatusNoContent || value() != false {
		t.Fatalf("disable = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/settings/documents.autosave_enabled", token, map[string]any{"value": "false"})
	if code != http.StatusBadRequest || value() != false {
		t.Fatalf("invalid value = %d, %v", code, body)
	}
}
