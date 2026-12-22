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
	"github.com/TonkaGo/TonkaGoCore/internal/web"
	"github.com/TonkaGo/TonkaGoCore/site"
)

func TestDocumentControllerKeySelection(t *testing.T) {
	_, auth, db, state := testState(t)
	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/layout.html":            &fstest.MapFile{Data: []byte(`{{ template "content" . }}`)},
		"site/documents/default.html": &fstest.MapFile{Data: []byte(`{{ define "content" }}TMPL:{{ .Controller.Value }}{{ end }}`)},
		"site/documents/keyed.html":   &fstest.MapFile{Data: []byte(`{{ define "content" }}KEYED:{{ .Controller.Value }}{{ end }}`)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	state.DocumentControllers, err = site.NewRegistry([]site.Registration{
		{Template: "site/documents/default.html", Controller: func(context.Context, site.DocumentRequest) (map[string]any, error) {
			return map[string]any{"Value": "template"}, nil
		}},
		{Template: "site/documents/default.html", Key: "variant", Controller: func(ctx context.Context, req site.DocumentRequest) (map[string]any, error) {
			c := site.NewContext(ctx, req)
			product := site.Object{Data: map[string]any{"title": "Chair", "sku": "C1"}}
			text, err := c.Translate("product.summary", "shop", site.Vars{"name": product.Data["title"], "sku": product.Data["sku"]})
			return site.Vars{"Value": text}, err
		}, View: "site/documents/keyed.html"},
	})
	if err != nil {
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
	code, body := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents", token,
		map[string]any{"site_id": 1, "parent_id": 1, "key": "keyed-page", "type": "document", "language": "de"})
	if code != http.StatusCreated {
		t.Fatalf("create = %d: %v", code, body)
	}
	id := int(apiMap(t, body)["id"].(float64))
	code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents/"+itoa(id)+"/publish", token,
		map[string]any{"editables": []any{}})
	if code != http.StatusOK {
		t.Fatalf("publish = %d: %v", code, body)
	}
	code, body = apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/sites/1", token,
		map[string]any{"root_document_id": id, "domains": []string{"keyed.example"}})
	if code != http.StatusOK {
		t.Fatalf("site = %d: %v", code, body)
	}

	get := func() (int, string) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://keyed.example/", nil))
		return rec.Code, rec.Body.String()
	}
	if code, body := get(); code != http.StatusOK || body != "TMPL:template" {
		t.Fatalf("default render = %d, %q; want TMPL:template", code, body)
	}

	// Unknown controller keys are rejected at save time.
	code, body = apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/documents/"+itoa(id)+"/settings", token,
		map[string]any{"template": "site/documents/default.html", "language": "de", "controller": "nope"})
	if code != http.StatusBadRequest {
		t.Fatalf("unknown controller settings = %d: %v, want 400", code, body)
	}

	code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/translations", token, map[string]any{"domain": "shop", "key": "product.summary", "language": "de", "text": "{sku} - {name} ({sku})"})
	if code != http.StatusNoContent {
		t.Fatalf("translation: %d %v", code, body)
	}
	// Pin the variant controller: render and preview switch data and view.
	code, body = apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/documents/"+itoa(id)+"/settings", token,
		map[string]any{"template": "site/documents/default.html", "language": "de", "controller": "variant"})
	if code != http.StatusOK {
		t.Fatalf("settings = %d: %v", code, body)
	}
	if got := apiMap(t, body)["controller"]; got != "variant" {
		t.Fatalf("controller in response = %v, want variant", got)
	}
	// Cross-template assignment also validates (controller selection
	// is template-independent, like a document controller action).
	code, body = apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/documents/"+itoa(id)+"/settings", token,
		map[string]any{"template": "site/documents/keyed.html", "language": "de", "controller": "variant"})
	if code != http.StatusOK {
		t.Fatalf("cross-template settings = %d: %v, want 200", code, body)
	}
	if code, body := get(); code != http.StatusOK || body != "KEYED:C1 - Chair (C1)" {
		t.Fatalf("keyed render = %d, %q; want KEYED:C1 - Chair (C1)", code, body)
	}
	preview := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/api/v1/documents/"+itoa(id)+"/preview", nil)
	req.Header.Set("Cookie", cookie)
	handler.ServeHTTP(preview, req)
	if preview.Code != http.StatusOK || !strings.Contains(preview.Body.String(), "KEYED:C1 - Chair (C1)") {
		t.Fatalf("preview = %d, %q; want keyed view + data", preview.Code, preview.Body.String())
	}
}

func TestControllersEndpointListsRegistered(t *testing.T) {
	_, auth, db, state := testState(t)
	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/layout.html":            &fstest.MapFile{Data: []byte(`{{ template "content" . }}`)},
		"site/documents/default.html": &fstest.MapFile{Data: []byte(`{{ define "content" }}ok{{ end }}`)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	state.DocumentControllers, err = site.NewRegistry([]site.Registration{
		{Template: "site/documents/default.html", Controller: func(context.Context, site.DocumentRequest) (map[string]any, error) {
			return map[string]any{"Value": "template"}, nil
		}},
		{SiteKey: "default", Template: "site/documents/default.html", Key: "variant", Controller: func(context.Context, site.DocumentRequest) (map[string]any, error) {
			return map[string]any{"Value": "keyed"}, nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := http.NewServeMux()
	handler.Handle("/admin/", admin.Router(state, render.NewThemeResolverFromEngine(templates)))
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookie, _ := loggedInAPISession(t, handler)

	anon := httptest.NewRecorder()
	handler.ServeHTTP(anon, httptest.NewRequest(http.MethodGet, "/admin/api/v1/controllers?site_id=1", nil))
	if anon.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous controllers = %d, want 401", anon.Code)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/api/v1/controllers?template=site/documents/default.html&site_id=1", nil)
	req.Header.Set("Cookie", cookie)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("controllers = %d: %s, want 200", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"key":"variant"`) || !strings.Contains(body, `"key":"site/documents/default.html"`) {
		t.Fatalf("controllers body = %s, want variant + default template entries", body)
	}
	if !strings.Contains(body, `"default":true`) {
		t.Fatalf("controllers body = %s, want default flag on template entry", body)
	}
}
