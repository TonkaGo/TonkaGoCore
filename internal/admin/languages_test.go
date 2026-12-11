package admin_test

import (
	"net/http"
	"testing"
)

func TestAPILanguagesLifecycle(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// The migration seeds the default language.
	code, list := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/languages", "", nil)
	if code != http.StatusOK {
		t.Fatalf("list = %d", code)
	}
	languages, _ := list.([]any)
	if len(languages) != 1 {
		t.Fatalf("languages = %v", list)
	}
	first := apiMap(t, languages[0])
	if first["code"] != "de" || first["is_default"] != true {
		t.Fatalf("seeded language = %v", first)
	}

	// Create a second language.
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/languages", token, map[string]any{
		"code": "EN", "name": "Englisch", "is_default": false, "active": true,
	})
	if code != http.StatusCreated {
		t.Fatalf("create = %d, %v", code, created)
	}
	if apiMap(t, created)["code"] != "en" {
		t.Fatalf("code must be lowercased: %v", created)
	}

	// Invalid language → 400 with field errors.
	code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/languages", token, map[string]any{
		"code": "", "name": "",
	})
	if code != http.StatusBadRequest || parseError(t, apiMap(t, body)).Error.Code != "validation_failed" {
		t.Fatalf("invalid create = %d, %v", code, body)
	}

	// Making it the default clears the other flag.
	code, updated := apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/languages/en", token, map[string]any{
		"name": "English", "is_default": true, "active": true,
	})
	if code != http.StatusOK || apiMap(t, updated)["is_default"] != true {
		t.Fatalf("update = %d, %v", code, updated)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/languages", "", nil)
	if code != http.StatusOK {
		t.Fatalf("re-list = %d", code)
	}
	languages, _ = body.([]any)
	for _, entry := range languages {
		entryMap := apiMap(t, entry)
		if entryMap["code"] != "en" && entryMap["is_default"] == true {
			t.Fatalf("old default must be cleared: %v", entryMap)
		}
	}

	// The default language cannot be deleted.
	_, body = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/languages/en", token, nil)
	if body == nil {
		t.Fatal("delete default must answer with the envelope")
	}

	// Non-default deletes fine.
	code, _ = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/languages/en", token, map[string]any{
		"name": "English", "is_default": false, "active": true,
	})
	if code != http.StatusOK {
		t.Fatalf("re-update = %d", code)
	}
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/languages/en", token, nil)
	if code != http.StatusNoContent {
		t.Fatalf("delete = %d", code)
	}

	// Without the permission everything is forbidden.
	if _, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "Korrekt-Pferd-42-Batterie!", "Editor", false); err != nil {
		t.Fatalf("create editor: %v", err)
	}
	editorCookies, editorToken := loginAs(t, handler, "editor", "Korrekt-Pferd-42-Batterie!")
	code, body = apiRequest(t, handler, editorCookies, http.MethodPost, "/admin/api/v1/languages", editorToken, map[string]any{
		"code": "fr", "name": "Französisch",
	})
	if code != http.StatusForbidden || parseError(t, apiMap(t, body)).Error.Code != "forbidden" {
		t.Fatalf("denied create = %d, %v", code, body)
	}
}
