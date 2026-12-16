package admin_test

// Quick search endpoint: SQL fallback hits across documents, assets and
// objects; unauthorized without list rights.

import (
	"fmt"
	"net/http"
	"testing"
)

func TestAPIQuickSearch(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}

	cookies, token := loggedInAPISession(t, handler)

	// One document, one object.
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{"parent_id": 1, 
		"site_id": 1, "key": "impressum", "type": "document",
	})
	if code != http.StatusCreated {
		t.Fatalf("create document = %d, %v", code, created)
	}
	code, created = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/objects", token, map[string]any{
		"kind": "folder", "key": "impressum-folder",
	})
	if code != http.StatusCreated {
		t.Fatalf("create object = %d, %v", code, created)
	}

	// Empty term returns no hits but no error.
	code, body := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/search/quick?q=", "", nil)
	if code != http.StatusOK {
		t.Fatalf("empty search = %d, %v", code, body)
	}

	// The term matches both elements.
	code, body = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/search/quick?q=impressum", "", nil)
	if code != http.StatusOK {
		t.Fatalf("search = %d, %v", code, body)
	}
	hits, _ := body.([]any)
	if len(hits) < 2 {
		t.Fatalf("hits = %v", body)
	}
	kinds := map[string]bool{}
	for _, hit := range hits {
		row, _ := hit.(map[string]any)
		kinds[row["kind"].(string)] = true
	}
	if !kinds["document"] || !kinds["object"] {
		t.Fatalf("kinds = %v", kinds)
	}

	// A user without list rights on / is forbidden.
	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users", token, map[string]any{
		"username": "guest", "email": "guest@example.com", "display_name": "Guest",
		"password": "Korrekt-Pferd-42-Batterie!", "language": "de", "is_admin": false,
	})
	if code != http.StatusCreated {
		t.Fatalf("create guest = %d", code)
	}
	guestCookies, guestToken := loginAs(t, handler, "guest", "Korrekt-Pferd-42-Batterie!")
	code, body = apiRequest(t, handler, guestCookies, http.MethodGet, "/admin/api/v1/search/quick?q=impressum", guestToken, nil)
	if code != http.StatusForbidden || parseError(t, apiMap(t, body)).Error.Code != "forbidden" {
		t.Fatalf("denied search = %d, %v", code, body)
	}
}

func TestAPISelectorSearchFiltersBeforeLimit(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookies, _ := loggedInAPISession(t, handler)
	for i := 0; i < 55; i++ {
		name := fmt.Sprintf("selector-%02d", i)
		if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO assets (filename, path, type) VALUES ($1, $2, 'image')`, name, "/"+name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO assets (filename, path, type) VALUES ('selector-z-folder', '/selector-z-folder', 'folder'), ('selector-z-video', '/selector-z-video', 'video')`); err != nil {
		t.Fatal(err)
	}
	code, body := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/search/selector?q=selector&kind=asset&type=folder&type=video&limit=2", "", nil)
	hits, _ := body.([]any)
	if code != http.StatusOK || len(hits) != 2 {
		t.Fatalf("filtered search = %d, %v", code, body)
	}
	for _, hit := range hits {
		row := apiMap(t, hit)
		if row["type"] != "folder" && row["type"] != "video" {
			t.Fatalf("unexpected subtype: %v", row)
		}
	}
	code, _ = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/search/selector?q=selector&kind=asset&type=page", "", nil)
	if code != http.StatusBadRequest {
		t.Fatalf("invalid subtype status = %d", code)
	}
	code, _ = apiRequest(t, handler, "", http.MethodGet, "/admin/api/v1/search/selector?q=selector&kind=asset", "", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated selector search = %d", code)
	}
}
