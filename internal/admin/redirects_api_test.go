package admin_test

// Redirect targets must stay local (open-redirect guard): absolute
// URLs, protocol-relative targets and backslash tricks are refused
// at the API; the shared JSON body limit rejects oversized payloads.

import (
	"net/http"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func TestAPIRedirectTargetMustBeLocal(t *testing.T) {
	handler, auth, db, state := testState(t)
	state.Redirects = store.NewRedirects(db.Queries())
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	for _, target := range []string{
		"https://evil.example/phish",
		"http://evil.example",
		"//evil.example/phish",
		"/\\evil.example",
		"evil.example",
		"javascript:alert(1)",
	} {
		code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/redirects", token, map[string]any{
			"source": "/old", "target": target, "status_code": 301,
		})
		if code != http.StatusBadRequest {
			t.Fatalf("target %q = %d, want 400: %v", target, code, body)
		}
	}

	// A local target is accepted and can be updated/deleted again.
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/redirects", token, map[string]any{
		"source": "/old", "target": "/neu", "status_code": 301,
	})
	if code != http.StatusCreated {
		t.Fatalf("local target = %d, want 201: %v", code, created)
	}
	id := int(apiMap(t, created)["id"].(float64))

	code, body := apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/redirects/"+itoa(id), token, map[string]any{
		"source": "/old", "target": "https://evil.example", "status_code": 301,
	})
	if code != http.StatusBadRequest {
		t.Fatalf("update to external target = %d, want 400: %v", code, body)
	}

	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/redirects/"+itoa(id), token, nil)
	if code != http.StatusNoContent {
		t.Fatalf("delete = %d, want 204", code)
	}
}

func TestAPIJSONBodyLimit(t *testing.T) {
	handler, auth, db, state := testState(t)
	state.Redirects = store.NewRedirects(db.Queries())
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// >16 MiB JSON body: the shared decoder caps the read, so the
	// oversized payload is rejected instead of being buffered.
	huge := strings.Repeat("a", (16<<20)+1024)
	code, _ := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/redirects", token, map[string]any{
		"source": "/" + huge, "target": "/neu", "status_code": 301,
	})
	if code == http.StatusCreated {
		t.Fatalf("oversized body = %d, want rejection", code)
	}
}
