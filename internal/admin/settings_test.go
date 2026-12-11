package admin_test

import (
	"net/http"
	"testing"
)

func TestAPISettingsAndTranslations(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}

	cookies, token := loggedInAPISession(t, handler)

	// Catalog shows the seeded settings.
	code, catalog := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/settings", "", nil)
	if code != http.StatusOK {
		t.Fatalf("catalog = %d", code)
	}
	entries, _ := catalog.([]any)
	if len(entries) < 2 {
		t.Fatalf("catalog = %v", catalog)
	}

	// Update a whitelisted setting.
	code, _ = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/settings/date_format", token, map[string]any{
		"value": "Y-m-d",
	})
	if code != http.StatusNoContent {
		t.Fatalf("update = %d", code)
	}
	code, catalogBody := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/settings", "", nil)
	if code != http.StatusOK {
		t.Fatalf("catalog after update = %d", code)
	}
	entries, _ = catalogBody.([]any)
	found := false
	for _, entry := range entries {
		entryMap := apiMap(t, entry)
		if entryMap["key"] == "date_format" && entryMap["value"] == "Y-m-d" {
			found = true
		}
	}
	if !found {
		t.Fatalf("updated value missing: %v", catalog)
	}

	// Unknown settings are refused.
	code, body := apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/settings/secret_key", token, map[string]any{
		"value": "hack",
	})
	if code != http.StatusNotFound {
		t.Fatalf("unknown setting = %d, want 404", code)
	}
	_ = body

	// Empty date format is rejected.
	code, body = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/settings/date_format", token, map[string]any{
		"value": "",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("empty format = %d, want 400", code)
	}
	_ = body

	// Translations: upsert, list by language, delete.
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/translations", token, map[string]any{
		"key": "footer.imprint", "language": "de", "text": "Impressum",
	})
	if code != http.StatusNoContent {
		t.Fatalf("upsert = %d", code)
	}
	code, list := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/translations?language=de", "", nil)
	if code != http.StatusOK {
		t.Fatalf("list by language = %d", code)
	}
	rows, _ := list.([]any)
	if len(rows) != 1 || apiMap(t, rows[0])["key"] != "footer.imprint" {
		t.Fatalf("translations = %v", list)
	}

	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/translations", token, map[string]any{
		"domain": "studio", "key": "footer.imprint", "language": "de", "text": "Studio",
	})
	if code != http.StatusNoContent {
		t.Fatalf("studio upsert = %d", code)
	}
	code, studioList := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/translations?domain=studio", "", nil)
	studioRows, _ := studioList.([]any)
	if code != http.StatusOK || len(studioRows) != 1 || apiMap(t, studioRows[0])["text"] != "Studio" {
		t.Fatalf("studio translations = %d, %v", code, studioList)
	}
	code, domains := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/translations?domains=true", "", nil)
	if code != http.StatusOK || len(domains.([]any)) < 2 {
		t.Fatalf("domains = %d, %v", code, domains)
	}

	// Invalid key is rejected.
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/translations", token, map[string]any{
		"key": " ", "language": "de", "text": "x",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("invalid key = %d, want 400", code)
	}
	_ = body

	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/translations/footer.imprint", token, nil)
	if code != http.StatusNoContent {
		t.Fatalf("delete = %d", code)
	}
	code, studioList = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/translations?domain=studio", "", nil)
	studioRows, _ = studioList.([]any)
	if code != http.StatusOK || len(studioRows) != 1 {
		t.Fatalf("studio after messages delete = %d, %v", code, studioList)
	}
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/translations/footer.imprint", token, nil)
	if code != http.StatusNotFound {
		t.Fatalf("second delete = %d, want 404", code)
	}

	// Mutations need the settings.manage permission.
	if _, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "Korrekt-Pferd-42-Batterie!", "Editor", false); err != nil {
		t.Fatalf("create editor: %v", err)
	}
	editorCookies, editorToken := loginAs(t, handler, "editor", "Korrekt-Pferd-42-Batterie!")
	code, body = apiRequest(t, handler, editorCookies, http.MethodPost, "/admin/api/v1/translations", editorToken, map[string]any{
		"key": "x.y", "language": "de", "text": "x",
	})
	if code != http.StatusForbidden || parseError(t, apiMap(t, body)).Error.Code != "forbidden" {
		t.Fatalf("denied translation = %d, %v", code, body)
	}
}
