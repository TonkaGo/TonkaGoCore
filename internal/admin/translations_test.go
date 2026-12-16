package admin_test

// Translation linking (editor-style): same-type pages/snippets share
// one translation_group_id; the group members are listed per document.

import (
	"net/http"
	"testing"
)

func TestAPIDocumentTranslations(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// Languages beyond the seeded German.
	for _, language := range []map[string]any{
		{"code": "en", "name": "English"},
		{"code": "fr", "name": "Français"},
	} {
		code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/languages", token, language)
		if code != http.StatusCreated {
			t.Fatalf("create language = %d, %v", code, body)
		}
	}

	// Three pages: two German-language roots plus one English.
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{"parent_id": 1, 
		"site_id": 1, "key": "home", "type": "document", "language": "de",
	})
	if code != http.StatusCreated {
		t.Fatalf("create de = %d, %v", code, created)
	}
	deID := int(apiMap(t, created)["id"].(float64))
	code, created = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{"parent_id": 1, 
		"site_id": 1, "key": "home-en", "type": "document", "language": "en",
	})
	if code != http.StatusCreated {
		t.Fatalf("create en = %d, %v", code, created)
	}
	enID := int(apiMap(t, created)["id"].(float64))

	// Link en into de's group.
	code, body := apiRequest(t, handler, cookies, http.MethodPost,
		"/admin/api/v1/documents/"+itoa(deID)+"/translations/"+itoa(enID), token, nil)
	if code != http.StatusOK {
		t.Fatalf("link = %d, %v", code, body)
	}

	// Both list each other (group members).
	code, body = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/documents/"+itoa(deID)+"/translations", "", nil)
	if code != http.StatusOK {
		t.Fatalf("list = %d, %v", code, body)
	}
	members, _ := body.([]any)
	if len(members) != 2 {
		t.Fatalf("members = %v", body)
	}

	// Same language is refused.
	code, created = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{"parent_id": 1, 
		"site_id": 1, "key": "home-de2", "type": "document", "language": "de",
	})
	if code != http.StatusCreated {
		t.Fatalf("create de2 = %d", code)
	}
	de2ID := int(apiMap(t, created)["id"].(float64))
	code, body = apiRequest(t, handler, cookies, http.MethodPost,
		"/admin/api/v1/documents/"+itoa(deID)+"/translations/"+itoa(de2ID), token, nil)
	if code != http.StatusBadRequest {
		t.Fatalf("same language link = %d, %v", code, body)
	}

	// Different types are refused.
	code, created = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{"parent_id": 1, 
		"site_id": 1, "key": "snippet-de", "type": "snippet", "language": "fr",
	})
	if code != http.StatusCreated {
		t.Fatalf("create snippet = %d", code)
	}
	snippetID := int(apiMap(t, created)["id"].(float64))
	code, body = apiRequest(t, handler, cookies, http.MethodPost,
		"/admin/api/v1/documents/"+itoa(deID)+"/translations/"+itoa(snippetID), token, nil)
	if code != http.StatusBadRequest {
		t.Fatalf("type mismatch link = %d, %v", code, body)
	}

	// Unlink removes the group membership.
	code, body = apiRequest(t, handler, cookies, http.MethodDelete,
		"/admin/api/v1/documents/"+itoa(deID)+"/translations/"+itoa(enID), token, nil)
	if code != http.StatusOK {
		t.Fatalf("unlink = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/documents/"+itoa(deID)+"/translations", "", nil)
	members, _ = body.([]any)
	if code != http.StatusOK || len(members) != 1 {
		t.Fatalf("members after unlink = %d, %v", code, body)
	}

	// CreateTranslation: /home-en (en root page) → /de/home-en,
	// linked, with copied draft content on inherit.
	code, created = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{
		"site_id": 1, "parent_id": enID, "key": "test", "type": "document", "language": "en",
	})
	if code != http.StatusCreated {
		t.Fatalf("create en/test = %d, %v", code, created)
	}
	enTestID := int(apiMap(t, created)["id"].(float64))
	code, saved := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents/"+itoa(enTestID)+"/save", token, map[string]any{
		"editables": []map[string]any{{"name": "headline", "type": "input", "data": map[string]any{"text": "English headline"}}},
	})
	if code != http.StatusOK {
		t.Fatalf("save en/test = %d, %v", code, saved)
	}
	code, created = apiRequest(t, handler, cookies, http.MethodPost,
		"/admin/api/v1/documents/"+itoa(enTestID)+"/translations/create", token,
		map[string]any{"language": "de", "inherit": true})
	if code != http.StatusCreated {
		t.Fatalf("create translation = %d, %v", code, created)
	}
	createdMap := apiMap(t, created)
	if createdMap["path"] != "/de/home-en/test" || createdMap["language"] != "de" {
		t.Fatalf("translation = %v, want /de/home-en/test (de)", createdMap)
	}
	deTestID := int(createdMap["id"].(float64))
	// Group membership both ways.
	code, body = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/documents/"+itoa(enTestID)+"/translations", "", nil)
	if code != http.StatusOK {
		t.Fatalf("list after create = %d, %v", code, body)
	}
	members, _ = body.([]any)
	if len(members) != 2 {
		t.Fatalf("members after create = %v, want 2", body)
	}
	// Inherited content check via the publish-version flow: the
	// copied draft is version 1 of the new document; publishing
	// that version makes the headline live (the plain publish
	// endpoint would overwrite live editables with its payload).
	code, published := apiRequest(t, handler, cookies, http.MethodPost,
		"/admin/api/v1/documents/"+itoa(deTestID)+"/versions/1/publish", token, nil)
	if code != http.StatusOK {
		t.Fatalf("publish inherited version = %d, %v", code, published)
	}
	// The detail read stays live-only for pages (draft text is not
	// in "editables" until published) — the preview above is the
	// working-state proof; here we only pin the new document shape.
	code, detail := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/documents/"+itoa(deTestID), "", nil)
	if code != http.StatusOK {
		t.Fatalf("detail de/test = %d, %v", code, detail)
	}
	detailMap := apiMap(t, detail)
	if detailMap["path"] != "/de/home-en/test" || detailMap["published"] != true {
		t.Fatalf("detail = %v, want published /de/home-en/test", detailMap)
	}
	found := false
	for _, editable := range detailMap["editables"].([]any) {
		entry := editable.(map[string]any)
		if entry["name"] == "headline" && entry["data"].(map[string]any)["text"] == "English headline" {
			found = true
		}
	}
	if !found {
		t.Fatalf("inherited editables after publish = %v", detailMap["editables"])
	}
	// Second creation into the same language conflicts cleanly (409,
	// no raw unique violation text).
	code, body = apiRequest(t, handler, cookies, http.MethodPost,
		"/admin/api/v1/documents/"+itoa(enTestID)+"/translations/create", token,
		map[string]any{"language": "de", "inherit": false})
	if code != http.StatusConflict {
		t.Fatalf("duplicate translation = %d, %v, want 409", code, body)
	}

	// The link is ID-based (translation_group_id): moving the linked
	// English page to a new parent keeps the group, and the German
	// source still lists it under its new path.
	code, created = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{
		"site_id": 1, "parent_id": enID, "key": "archive", "type": "folder", "language": "en",
	})
	if code != http.StatusCreated {
		t.Fatalf("create archive folder = %d, %v", code, created)
	}
	archiveID := int(apiMap(t, created)["id"].(float64))
	code, body = apiRequest(t, handler, cookies, http.MethodPost,
		"/admin/api/v1/documents/"+itoa(enTestID)+"/move", token, map[string]any{"parent_id": archiveID})
	if code != http.StatusOK {
		t.Fatalf("move linked page = %d, %v", code, body)
	}
	moved := apiMap(t, body)
	if moved["path"] != "/home-en/archive/test" {
		t.Fatalf("moved path = %v, want /home-en/archive/test", moved)
	}
	// German source still lists the moved member by ID (path updated).
	code, body = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/documents/"+itoa(deTestID)+"/translations", "", nil)
	if code != http.StatusOK {
		t.Fatalf("list after move = %d, %v", code, body)
	}
	members, _ = body.([]any)
	if len(members) != 2 {
		t.Fatalf("members after move = %v, want 2", body)
	}
	byID := map[float64]map[string]any{}
	for _, member := range members {
		entry := member.(map[string]any)
		byID[entry["id"].(float64)] = entry
	}
	movedMember, ok := byID[float64(enTestID)]
	if !ok || movedMember["path"] != "/home-en/archive/test" {
		t.Fatalf("moved member in group = %v, want en/test at new path", movedMember)
	}
	// Rename also keeps the link (ID-based, path follows).
	code, body = apiRequest(t, handler, cookies, http.MethodPost,
		"/admin/api/v1/documents/"+itoa(enTestID)+"/rename", token, map[string]any{"key": "moved-test"})
	if code != http.StatusOK {
		// Rename endpoint may answer with the updated document or ok; accept 200 only.
		t.Fatalf("rename linked page = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/documents/"+itoa(deTestID)+"/translations", "", nil)
	if code != http.StatusOK {
		t.Fatalf("list after rename = %d, %v", code, body)
	}
	members, _ = body.([]any)
	if len(members) != 2 {
		t.Fatalf("members after rename = %v, want 2", body)
	}
}
