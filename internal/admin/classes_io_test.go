package admin_test

// Class definition import/export (editor-style bulk export): JSON
// round-trip creates and updates classes.

import (
	"net/http"
	"testing"
)

func TestAPIClassImportExport(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	definition := map[string]any{
		"fields": []any{
			map[string]any{"name": "title", "type": "input", "required": true, "localized": true},
			map[string]any{"name": "price", "type": "number"},
		},
	}

	// Create a class and export it.
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/classes", token, map[string]any{
		"name": "Product", "key": "product", "definition": definition,
	})
	if code != http.StatusCreated {
		t.Fatalf("create = %d, %v", code, created)
	}
	classID := int(apiMap(t, created)["id"].(float64))

	code, body := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/classes/"+itoa(classID)+"/export", "", nil)
	if code != http.StatusOK {
		t.Fatalf("export = %d, %v", code, body)
	}
	exported := apiMap(t, body)
	if exported["kind"] != "tonkago.class" || exported["key"] != "product" {
		t.Fatalf("export shape = %v", exported)
	}

	// Import under a new key creates a second class.
	imported := map[string]any{
		"kind": "tonkago.class", "key": "product_v2", "name": "ProductV2",
		"definition": exported["definition"],
	}
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/classes/import", token, imported)
	if code != http.StatusCreated {
		t.Fatalf("import new = %d, %v", code, body)
	}
	if apiMap(t, body)["key"] != "product_v2" {
		t.Fatalf("imported = %v", body)
	}

	// Import onto the existing key updates the definition.
	imported["key"] = "product"
	imported["name"] = "Product"
	imported["definition"] = map[string]any{
		"fields": []any{
			map[string]any{"name": "title", "type": "input", "required": true, "localized": true},
		},
	}
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/classes/import", token, imported)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("import data loss = %d, %v", code, body)
	}

	imported["confirm_data_loss"] = true
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/classes/import", token, imported)
	if code != http.StatusOK || apiMap(t, body)["imported"] != true {
		t.Fatalf("import update = %d, %v", code, body)
	}

	// Bad kind and missing definition are rejected.
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/classes/import", token, map[string]any{
		"kind": "tonkago.other", "name": "X", "definition": definition,
	})
	if code != http.StatusBadRequest {
		t.Fatalf("bad kind = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/classes/import", token, map[string]any{
		"kind": "tonkago.class", "name": "X",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("missing definition = %d, %v", code, body)
	}

	// A user without classes.manage is forbidden.
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users", token, map[string]any{
		"username": "nobody", "email": "nobody@example.com", "display_name": "N",
		"password": "Korrekt-Pferd-42-Batterie!", "language": "de", "is_admin": false,
	})
	if code != http.StatusCreated {
		t.Fatalf("create user = %d", code)
	}
	nobodyCookies, nobodyToken := loginAs(t, handler, "nobody", "Korrekt-Pferd-42-Batterie!")
	code, _ = apiRequest(t, handler, nobodyCookies, http.MethodGet, "/admin/api/v1/classes/"+itoa(classID)+"/export", nobodyToken, nil)
	if code != http.StatusForbidden {
		t.Fatalf("denied export = %d", code)
	}
	code, _ = apiRequest(t, handler, nobodyCookies, http.MethodPost, "/admin/api/v1/classes/import", nobodyToken, map[string]any{
		"kind": "tonkago.class", "name": "X", "definition": definition,
	})
	if code != http.StatusForbidden {
		t.Fatalf("denied import = %d", code)
	}
}
