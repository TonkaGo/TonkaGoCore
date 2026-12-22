package admin_test

// Site refinement (editor-style): redirect_to_main_domain and
// per-language error documents (Accept-Language selection).

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
)

func TestAPISiteRedirectAndErrorDocs(t *testing.T) {
	adminHandler, auth, db, state := testState(t)
	// The public delivery (redirects + error pages) lives in the web
	// router; both share the same state behind a mux like app.go. The
	// site templates come from an isolated fixture (the studio-less test
	// engine would have none).
	templates, err := render.LoadTemplateEngine(testSiteTheme(), "")
	if err != nil {
		t.Fatalf("load templates: %v", err)
	}
	handler := http.NewServeMux()
	handler.Handle("/admin", adminHandler)
	handler.Handle("/admin/", adminHandler)
	handler.Handle("/", web.Router(state, render.NewThemeResolverFromEngine(templates)))
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// A language for the localized error page.
	code, _ := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/languages", token, map[string]any{
		"code": "en", "name": "English",
	})
	if code != http.StatusCreated {
		t.Fatalf("create language = %d", code)
	}

	// Two published pages as error documents (German default + English).
	makePage := func(key string) int {
		code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{"parent_id": 1,
			"site_id": 1, "key": key, "type": "document", "language": "de",
		})
		if code != http.StatusCreated {
			t.Fatalf("create %s = %d", key, code)
		}
		id := int(apiMap(t, created)["id"].(float64))
		code, _ = apiRequest(t, handler, cookies, http.MethodPost,
			"/admin/api/v1/documents/"+itoa(id)+"/publish", token,
			map[string]any{"editables": []any{
				map[string]any{"name": "headline", "type": "input", "data": map[string]any{"text": key}},
			}})
		if code != http.StatusOK {
			t.Fatalf("publish %s = %d", key, code)
		}
		return id
	}
	errorDE := makePage("fehlerseite")
	errorEN := makePage("error-page")

	// Configure the site: redirect + localized error docs.
	redirectTrue := true
	code, body := apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/sites/1", token, map[string]any{
		"root_document_id":        errorDE,
		"domains":                 []string{"main.test", "secondary.test"},
		"redirect_to_main_domain": redirectTrue,
		"error_document_id":       errorDE,
		"error_documents":         map[string]int64{"en": int64(errorEN)},
	})
	if code != http.StatusOK {
		t.Fatalf("update site = %d, %v", code, body)
	}

	serve := func(target string, headers map[string]string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, target, nil)
		for key, value := range headers {
			request.Header.Set(key, value)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}

	// The secondary domain redirects to the main domain.
	recorder := serve("http://secondary.test/irgendwas", nil)
	if recorder.Code != http.StatusFound {
		t.Fatalf("redirect = %d, body %s", recorder.Code, recorder.Body.String())
	}
	if location := recorder.Header().Get("Location"); location != "http://main.test/irgendwas" {
		t.Fatalf("location = %q", location)
	}

	// The main domain serves the German error page for 404s.
	recorder = serve("http://main.test/nicht-da", nil)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("404 = %d", recorder.Code)
	}
	if body := recorder.Body.String(); !strings.Contains(body, "fehlerseite") {
		t.Fatalf("default error page missing: %s", body)
	}

	// With Accept-Language en the English error page wins.
	recorder = serve("http://main.test/nicht-da", map[string]string{"Accept-Language": "en-GB,en;q=0.8"})
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("404 en = %d", recorder.Code)
	}
	if body := recorder.Body.String(); !strings.Contains(body, "error-page") {
		t.Fatalf("english error page missing: %s", body)
	}

	// Cleanup: reset the site (error docs and root cleared, since a
	// site root cannot be deleted) and delete the pages.
	var nilRoot *int64
	code, _ = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/sites/1", token, map[string]any{
		"redirect_to_main_domain": false,
		"root_document_id":        nilRoot,
		"error_document_id":       nilRoot,
		"error_documents":         map[string]int64{},
	})
	if code != http.StatusOK {
		t.Fatalf("reset site = %d", code)
	}
	for _, id := range []int{errorDE, errorEN} {
		code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/documents/"+itoa(id)+"?force=true", token, nil)
		if code != http.StatusNoContent {
			t.Fatalf("cleanup = %d", code)
		}
	}
}

func testSiteTheme() fstest.MapFS {
	return fstest.MapFS{
		"site/layout.html":            {Data: []byte(`<html><body>{{ template "nav" .Navigation }}{{ block "content" . }}{{ end }}</body></html>{{ define "nav" }}{{ range . }}<a href="{{ .URL }}">{{ .Label }}</a>{{ template "nav" .Children }}{{ end }}{{ end }}`)},
		"site/documents/default.html": {Data: []byte(`{{ define "content" }}{{ .Doc.Editable.Input "headline" }}{{ end }}`)},
	}
}
