package admin_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/site"
)

func TestEmailDocumentControllerPersonalizationPreview(t *testing.T) {
	_, auth, db, state := testState(t)
	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/layout.html":            &fstest.MapFile{Data: []byte(`{{ template "content" . }}`)},
		"site/documents/default.html": &fstest.MapFile{Data: []byte(`{{ define "content" }}ok{{ end }}`)},
		"site/emails/personal.html":   &fstest.MapFile{Data: []byte(`{{ with .Controller }}{{ .Greeting }}{{ end }}`)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	state.DocumentControllers, err = site.NewRegistry([]site.Registration{
		{Key: "personalize", Template: "site/documents/default.html", Controller: func(_ context.Context, request site.DocumentRequest) (map[string]any, error) {
			name, _ := request.Params["name"].(string)
			if name == "" {
				name = "Gast"
			}
			return map[string]any{"Greeting": "Hallo " + name}, nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	state.Documents.SetControllerKeyValidator(state.DocumentControllers)
	handler := http.NewServeMux()
	handler.Handle("/admin/", admin.Router(state, render.NewThemeResolverFromEngine(templates)))
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookie, token := loggedInAPISession(t, handler)

	code, body := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents", token,
		map[string]any{"site_id": 1, "parent_id": 1, "key": "mail-test", "type": "email", "template": "site/emails/personal.html", "language": "de"})
	if code != http.StatusCreated {
		t.Fatalf("create email doc = %d: %v", code, body)
	}
	id := int(apiMap(t, body)["id"].(float64))

	settings := func(extra map[string]any) (int, map[string]any) {
		payload := map[string]any{
			"template":      "site/emails/personal.html",
			"language":      "de",
			"email_subject": "Hi",
			"email_from":    "a@example.test",
		}
		for k, v := range extra {
			payload[k] = v
		}
		code, body := apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/documents/"+itoa(id)+"/settings", token, payload)
		return code, apiMap(t, body)
	}
	// Unknown controller keys are also rejected for email documents.
	if code, body := settings(map[string]any{"controller": "nope"}); code != http.StatusBadRequest {
		t.Fatalf("unknown controller on email doc = %d: %v, want 400", code, body)
	}
	if code, body := settings(map[string]any{"controller": "personalize"}); code != http.StatusOK {
		t.Fatalf("pin personalize = %d: %v, want 200", code, body)
	}
	code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents/"+itoa(id)+"/publish", token,
		map[string]any{"editables": []any{}})
	if code != http.StatusOK {
		t.Fatalf("publish = %d: %v", code, body)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/api/v1/documents/"+itoa(id)+"/preview", nil)
	req.Header.Set("Cookie", cookie)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Hallo Gast") {
		t.Fatalf("preview = %d, %q; want personalized greeting from controller", rec.Code, rec.Body.String())
	}
}
