package admin_test

// Field collections (editor-style Feldsammlungen): CRUD of the
// definitions plus object saves with deep entry validation.

import (
	"net/http"
	"testing"
)

func TestAPIFieldCollections(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// A target class for relations inside entries.
	company := map[string]any{
		"fields": []any{map[string]any{"name": "name", "type": "input"}},
	}
	code, _ := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/classes", token, map[string]any{
		"name": "Company", "definition": company,
	})
	if code != http.StatusCreated {
		t.Fatalf("create company class = %d", code)
	}

	// Create a collection with an input and a relation field.
	addressFields := map[string]any{
		"fields": []any{
			map[string]any{"name": "street", "type": "input", "required": true},
			map[string]any{"name": "contact", "type": "relation", "allowed_classes": []string{"Company"}},
		},
	}
	code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/fieldcollections", token, map[string]any{
		"key": "address", "title": "Adresse", "fields": addressFields,
	})
	if code != http.StatusCreated {
		t.Fatalf("create collection = %d, %v", code, body)
	}

	// List shows it.
	code, body = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/fieldcollections", "", nil)
	if code != http.StatusOK {
		t.Fatalf("list collections = %d, %v", code, body)
	}
	rows, _ := body.([]any)
	if len(rows) != 1 {
		t.Fatalf("collections = %v", body)
	}

	// A class referencing the collection.
	book := map[string]any{
		"fields": []any{
			map[string]any{"name": "title", "type": "input", "required": true},
			map[string]any{"name": "locations", "type": "fieldcollection", "options": []string{"address"}},
		},
	}
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/classes", token, map[string]any{
		"name": "AddressBook", "definition": book,
	})
	if code != http.StatusCreated {
		t.Fatalf("create book class = %d, %v", code, body)
	}

	// An object with one valid entry saves.
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/objects", token, map[string]any{
		"kind": "object", "key": "book-1", "class": "AddressBook",
		"data": map[string]any{
			"title": "Adressbuch",
			"locations": []any{
				map[string]any{"type": "address", "data": map[string]any{"street": "Hauptstrasse 1"}},
			},
		},
	})
	if code != http.StatusCreated {
		t.Fatalf("create object = %d, %v", code, body)
	}
	objectID := int(apiMap(t, body)["id"].(float64))

	// Unknown field inside the entry is rejected (deep validation).
	code, body = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/objects/"+itoa(objectID), token, map[string]any{
		"base_version": 1,
		"data": map[string]any{
			"title": "Adressbuch",
			"locations": []any{
				map[string]any{"type": "address", "data": map[string]any{"nope": "x"}},
			},
		},
	})
	if code != http.StatusBadRequest {
		t.Fatalf("unknown entry field = %d, %v", code, body)
	}

	// Unknown collection type is rejected.
	code, body = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/objects/"+itoa(objectID), token, map[string]any{
		"base_version": 1,
		"data": map[string]any{
			"title": "Adressbuch",
			"locations": []any{
				map[string]any{"type": "unknown_set", "data": map[string]any{}},
			},
		},
	})
	if code != http.StatusBadRequest {
		t.Fatalf("unknown collection = %d, %v", code, body)
	}

	// Required fields inside entries only gate publishing: the draft
	// save succeeds, the publish of that incomplete state fails.
	code, body = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/objects/"+itoa(objectID), token, map[string]any{
		"base_version": 1,
		"data": map[string]any{
			"title": "Adressbuch",
			"locations": []any{
				map[string]any{"type": "address", "data": map[string]any{}},
			},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("incomplete entry draft save = %d, %v", code, body)
	}
	draftVersion := int(apiMap(t, body)["version"].(float64))
	code, body = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/objects/"+itoa(objectID)+"/publish", token, map[string]any{
		"base_version": draftVersion,
	})
	if code != http.StatusBadRequest {
		t.Fatalf("publish with missing entry field = %d, %v", code, body)
	}
	// Restore the complete draft so later steps (unknown collection,
	// delete) still run against version 1 semantics below.
	code, body = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/objects/"+itoa(objectID), token, map[string]any{
		"base_version": draftVersion,
		"data": map[string]any{
			"title": "Adressbuch",
			"locations": []any{
				map[string]any{"type": "address", "data": map[string]any{"street": "Hauptstrasse"}},
			},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("restore complete draft = %d, %v", code, body)
	}

	// The original entry survives (deep validation did not corrupt it).
	code, _ = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/objects/"+itoa(objectID), "", nil)
	if code != http.StatusOK {
		t.Fatalf("object read = %d", code)
	}

	// Update replaces title and fields.
	code, body = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/fieldcollections/address", token, map[string]any{
		"title": "Adresse (neu)", "fields": map[string]any{
			"fields": []any{map[string]any{"name": "street", "type": "input", "required": true}},
		},
	})
	if code != http.StatusOK || apiMap(t, body)["title"] != "Adresse (neu)" {
		t.Fatalf("update collection = %d, %v", code, body)
	}

	// Delete works and the object save with the deleted key now fails.
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/fieldcollections/address", token, nil)
	if code != http.StatusOK {
		t.Fatalf("delete collection = %d", code)
	}
	code, _ = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/objects/"+itoa(objectID), token, map[string]any{
		"base_version": 1,
		"data": map[string]any{
			"title": "Adressbuch",
			"locations": []any{
				map[string]any{"type": "address", "data": map[string]any{"street": "x"}},
			},
		},
	})
	if code != http.StatusBadRequest {
		t.Fatalf("save with deleted collection = %d", code)
	}

	// Invalid keys and empty field sets are rejected.
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/fieldcollections", token, map[string]any{
		"key": "not an identifier", "fields": map[string]any{"fields": []any{}},
	})
	if code != http.StatusBadRequest {
		t.Fatalf("invalid key = %d", code)
	}

	// Non-admins are forbidden.
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users", token, map[string]any{
		"username": "plain", "email": "plain@example.com", "display_name": "P",
		"password": "Korrekt-Pferd-42-Batterie!", "language": "de", "is_admin": false,
	})
	if code != http.StatusCreated {
		t.Fatalf("create user = %d", code)
	}
	plainCookies, plainToken := loginAs(t, handler, "plain", "Korrekt-Pferd-42-Batterie!")
	code, _ = apiRequest(t, handler, plainCookies, http.MethodGet, "/admin/api/v1/fieldcollections", plainToken, nil)
	if code != http.StatusForbidden {
		t.Fatalf("denied list = %d", code)
	}
}
