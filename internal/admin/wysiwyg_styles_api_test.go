package admin_test

import (
	"net/http"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func TestWysiwygStylesAPIRequiresSession(t *testing.T) {
	handler, auth, db, state := testState(t)
	state.WysiwygStyles = []service.WysiwygStyle{{Label: "Einleitung", Tag: "p", Class: "tonkago-rte-lead"}}

	code, _ := apiRequest(t, handler, "", http.MethodGet, "/admin/api/v1/wysiwyg/styles", "", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated styles request = %d, want %d", code, http.StatusUnauthorized)
	}

	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, _ := loggedInAPISession(t, handler)
	code, body := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/wysiwyg/styles", "", nil)
	if code != http.StatusOK {
		t.Fatalf("styles request = %d, body %v", code, body)
	}
	styles, ok := body.([]any)
	if !ok || len(styles) != 1 {
		t.Fatalf("styles response = %#v", body)
	}
	style := apiMap(t, styles[0])
	if style["label"] != "Einleitung" || style["tag"] != "p" || style["class"] != "tonkago-rte-lead" {
		t.Fatalf("style response = %#v", style)
	}
}
