package admin_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
	"github.com/TonkaGo/TonkaGoCore/site"
)

type Probe struct{ site.Controller }

func (Probe) Own(c *site.Context) error   { return c.Render(site.Vars{"Value": "own"}) }
func (Probe) Plain(c *site.Context) error { return c.Render(site.Vars{"Value": "plain"}) }
func (Probe) Other(c *site.Context) error {
	return c.RenderView("site/documents/chosen.html", site.Vars{"Value": "other"})
}
func (Probe) Framed(c *site.Context) error {
	c.Layout("site/landing.html")
	return c.Render(site.Vars{"Value": "framed"})
}
func (Probe) Unsafe(c *site.Context) error { return c.RenderView("../secret.html", nil) }

// A selected controller decides on the view before the template of the
// document, on the public page and in the preview of the editor alike.
func TestSelectedControllerChoosesView(t *testing.T) {
	_, auth, db, state := testState(t)
	file := func(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }
	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/layout.html":            file(`{{ template "content" . }}`),
		"site/landing.html":           file(`LANDING {{ template "content" . }}`),
		"site/documents/default.html": file(`{{ define "content" }}DEFAULT:{{ .Controller.Value }}{{ end }}`),
		"site/documents/own.html":     file(`{{ define "content" }}OWN:{{ .Controller.Value }}{{ end }}`),
		"site/documents/chosen.html":  file(`{{ define "content" }}CHOSEN:{{ .Controller.Value }}{{ end }}`),
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if state.DocumentControllers, err = site.NewRegistry(site.MustActions(Probe{})); err != nil {
		t.Fatal(err)
	}
	state.Documents.SetControllerKeyValidator(state.DocumentControllers)
	handler := http.NewServeMux()
	handler.Handle("/admin/", admin.Router(state, render.NewThemeResolverFromEngine(templates)))
	handler.Handle("/", web.Router(state, render.NewThemeResolverFromEngine(templates)))
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookie, token := loggedInAPISession(t, handler)
	call := func(method, path string, body map[string]any, want int) any {
		t.Helper()
		code, answer := apiRequest(t, handler, cookie, method, "/admin/api/v1"+path, token, body)
		if code != want {
			t.Fatalf("%s %s = %d: %v, want %d", method, path, code, answer, want)
		}
		return answer
	}
	created := call(http.MethodPost, "/documents", map[string]any{"site_id": 1, "parent_id": 1, "key": "probe", "type": "document", "language": "de"}, http.StatusCreated)
	id := int(apiMap(t, created)["id"].(float64))
	document := "/documents/" + itoa(id)
	call(http.MethodPost, document+"/publish", map[string]any{"editables": []any{}}, http.StatusOK)
	call(http.MethodPut, "/sites/1", map[string]any{"root_document_id": id, "domains": []string{"probe.example"}}, http.StatusOK)

	for _, test := range []struct{ controller, want string }{
		{"", "DEFAULT:"},
		{"probe.own", "OWN:own"},
		{"probe.plain", "DEFAULT:plain"}, // without a file of its own
		{"probe.other", "CHOSEN:other"},
		{"probe.framed", "LANDING DEFAULT:framed"},
		{"probe.unsafe", ""},
	} {
		call(http.MethodPut, document+"/settings", map[string]any{"template": "site/documents/default.html", "language": "de", "controller": test.controller}, http.StatusOK)
		for name, request := range map[string]*http.Request{
			"public":  httptest.NewRequest(http.MethodGet, "http://probe.example/", nil),
			"preview": httptest.NewRequest(http.MethodGet, "/admin/api/v1"+document+"/preview", nil),
		} {
			request.Header.Set("Cookie", cookie)
			answer := httptest.NewRecorder()
			handler.ServeHTTP(answer, request)
			if test.want == "" {
				if answer.Code != http.StatusInternalServerError {
					t.Errorf("%s of %q = %d, want an error", name, test.controller, answer.Code)
				}
			} else if answer.Code != http.StatusOK || !strings.Contains(answer.Body.String(), test.want) {
				t.Errorf("%s of %q = %d, %q, want %q", name, test.controller, answer.Code, answer.Body.String(), test.want)
			}
		}
	}
}
