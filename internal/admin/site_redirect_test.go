package admin_test

// Redirect of unknown domains to the main domain of the default site
// (site setting, off by default, GET/HEAD only).
import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/web"
)

func TestUnknownDomainRedirectOptional(t *testing.T) {
	adminHandler, auth, db, state := testState(t)
	templates, err := render.LoadTemplateEngine(os.DirFS("../../templates"), "")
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

	// A published home page as the default site root.
	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{"parent_id": 1, 
		"site_id": 1, "key": "startseite", "type": "document", "language": "de",
	})
	if code != http.StatusCreated {
		t.Fatalf("create page = %d", code)
	}
	homeID := int(apiMap(t, created)["id"].(float64))
	code, _ = apiRequest(t, handler, cookies, http.MethodPost,
		"/admin/api/v1/documents/"+itoa(homeID)+"/publish", token, map[string]any{"editables": []any{}})
	if code != http.StatusOK {
		t.Fatalf("publish = %d", code)
	}
	code, _ = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/sites/1", token, map[string]any{
		"root_document_id": homeID,
		"domains":          []string{"main.test"},
	})
	if code != http.StatusOK {
		t.Fatalf("update site = %d", code)
	}

	serve := func(method, target string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, target, nil)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}

	// Default behavior: unknown hosts render the default site home,
	// no redirect, POST outside the root is a 404.
	recorder := serve(http.MethodGet, "http://fremd.test/")
	if recorder.Code != http.StatusOK {
		t.Fatalf("unknown host default = %d", recorder.Code)
	}
	recorder = serve(http.MethodPost, "http://fremd.test/formular")
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("unknown host POST = %d, want 404", recorder.Code)
	}

	// With the switch: GET redirects to the main domain with the path,
	// HEAD redirects, POST stays a 404.
	true_ := true
	code, _ = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/sites/1", token, map[string]any{
		"redirect_unknown_domains": true_,
	})
	if code != http.StatusOK {
		t.Fatalf("enable redirect = %d", code)
	}
	recorder = serve(http.MethodGet, "http://fremd.test/pfad")
	if recorder.Code != http.StatusFound {
		t.Fatalf("unknown host redirect = %d", recorder.Code)
	}
	if location := recorder.Header().Get("Location"); location != "http://main.test/pfad" {
		t.Fatalf("location = %q", location)
	}
	recorder = serve(http.MethodHead, "http://fremd.test/pfad")
	if recorder.Code != http.StatusFound {
		t.Fatalf("HEAD redirect = %d", recorder.Code)
	}
	recorder = serve(http.MethodPost, "http://fremd.test/formular")
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("POST with redirect = %d, want 404", recorder.Code)
	}
	// The main domain itself is not redirected (no loop).
	recorder = serve(http.MethodGet, "http://main.test/")
	if recorder.Code != http.StatusOK {
		t.Fatalf("main host = %d", recorder.Code)
	}
	if location := recorder.Header().Get("Location"); location != "" {
		t.Fatalf("main host redirected to %q", location)
	}

	// Without a main domain configured nothing redirects.
	code, _ = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/sites/1", token, map[string]any{
		"domains": []string{},
	})
	if code != http.StatusOK {
		t.Fatalf("clear domains = %d", code)
	}
	recorder = serve(http.MethodGet, "http://fremd.test/")
	if recorder.Code != http.StatusOK {
		t.Fatalf("no-domain redirect = %d", recorder.Code)
	}
}
