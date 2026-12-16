package admin_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/web"
)

func TestMultipleHomesAndDomainFallback(t *testing.T) {
	adminHandler, auth, db, state := testState(t)
	templates, err := render.LoadTemplateEngine(os.DirFS("../../templates"), "")
	if err != nil {
		t.Fatal(err)
	}
	handler := http.NewServeMux()
	handler.Handle("/admin/", adminHandler)
	handler.Handle("/", web.Router(state, render.NewThemeResolverFromEngine(templates)))
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookie, token := loggedInAPISession(t, handler)
	if code, _ := apiRequest(t, handler, "", http.MethodPost, "/admin/api/v1/sites", "", map[string]any{}); code != http.StatusForbidden {
		t.Fatalf("anonymous create = %d", code)
	}
	page := func(key string, parent *int) int {
		payload := map[string]any{"site_id": 1, "key": key, "type": "document", "language": "de"}
		if parent != nil {
			payload["parent_id"] = *parent
		}
		code, body := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents", token, payload)
		if code != http.StatusCreated {
			t.Fatalf("create page %s = %d: %v", key, code, body)
		}
		id := int(apiMap(t, body)["id"].(float64))
		code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents/"+itoa(id)+"/publish", token,
			map[string]any{"editables": []any{map[string]any{"name": "headline", "type": "input", "data": map[string]any{"text": key}}}})
		if code != http.StatusOK {
			t.Fatalf("publish %s = %d: %v", key, code, body)
		}
		return id
	}
	first := page("alpha-home", nil)
	second := page("beta-home", nil)
	child := page("child-page", &second)
	code, body := apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/sites/1", token,
		map[string]any{"root_document_id": first, "domains": []string{"alpha.example"}})
	if code != http.StatusOK {
		t.Fatalf("configure first = %d: %v", code, body)
	}
	code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/sites", token,
		map[string]any{"root_document_id": second, "domains": []string{"BETA.example"}})
	if code != http.StatusCreated {
		t.Fatalf("create second = %d: %v", code, body)
	}
	secondSite := int(apiMap(t, body)["id"].(float64))
	serve := func(url string, want string) {
		t.Helper()
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, url, nil))
		if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), want) {
			t.Fatalf("%s = %d, want %s: %s", url, recorder.Code, want, recorder.Body.String())
		}
	}
	serve("http://alpha.example/", "alpha-home")
	serve("http://beta.example/", "beta-home")
	navigation := httptest.NewRecorder()
	handler.ServeHTTP(navigation, httptest.NewRequest(http.MethodGet, "http://beta.example/", nil))
	if html := navigation.Body.String(); !strings.Contains(html, `href="/child-page"`) || strings.Contains(html, `href="/beta-home/child-page"`) {
		t.Fatalf("site-relative navigation missing: %s", html)
	}
	serve("http://beta.example/child-page", "child-page")
	code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents", token,
		map[string]any{"site_id": 1, "parent_id": first, "key": "other-site", "type": "link"})
	if code != http.StatusCreated {
		t.Fatalf("create site link = %d: %v", code, body)
	}
	link := int(apiMap(t, body)["id"].(float64))
	code, body = apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/documents/"+itoa(link)+"/settings", token,
		map[string]any{"link_document_id": child})
	if code != http.StatusOK {
		t.Fatalf("set link target = %d: %v", code, body)
	}
	code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents/"+itoa(link)+"/publish", token,
		map[string]any{"editables": []any{}})
	if code != http.StatusOK {
		t.Fatalf("publish link = %d: %v", code, body)
	}
	navigation = httptest.NewRecorder()
	handler.ServeHTTP(navigation, httptest.NewRequest(http.MethodGet, "http://alpha.example/", nil))
	if html := navigation.Body.String(); !strings.Contains(html, `href="https://beta.example/child-page"`) {
		t.Fatalf("cross-site navigation link missing: %s", html)
	}
	linkResponse := httptest.NewRecorder()
	handler.ServeHTTP(linkResponse, httptest.NewRequest(http.MethodGet, "http://alpha.example/other-site", nil))
	if linkResponse.Code != http.StatusFound || linkResponse.Header().Get("Location") != "https://beta.example/child-page" {
		t.Fatalf("cross-site link = %d, location %q", linkResponse.Code, linkResponse.Header().Get("Location"))
	}
	reference := func(host string, id int, want string) {
		t.Helper()
		result := httptest.NewRecorder()
		handler.ServeHTTP(result, httptest.NewRequest(http.MethodGet, host+"/_tonkago/document/"+itoa(id)+"?ref=test", nil))
		if result.Code != http.StatusFound || result.Header().Get("Location") != want || result.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("reference = %d, location %q, cache %q", result.Code, result.Header().Get("Location"), result.Header().Get("Cache-Control"))
		}
	}
	reference("http://alpha.example", child, "https://beta.example/child-page?ref=test")
	reference("http://beta.example", child, "/child-page?ref=test")
	code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents/"+itoa(child)+"/rename", token,
		map[string]any{"key": "renamed-child"})
	if code != http.StatusNoContent && code != http.StatusOK {
		t.Fatalf("rename target = %d: %v", code, body)
	}
	linkResponse = httptest.NewRecorder()
	handler.ServeHTTP(linkResponse, httptest.NewRequest(http.MethodGet, "http://alpha.example/other-site", nil))
	if linkResponse.Code != http.StatusFound || linkResponse.Header().Get("Location") != "https://beta.example/renamed-child" {
		t.Fatalf("renamed cross-site link = %d, location %q", linkResponse.Code, linkResponse.Header().Get("Location"))
	}
	reference("http://alpha.example", child, "https://beta.example/renamed-child?ref=test")
	missing := httptest.NewRecorder()
	handler.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "http://alpha.example/_tonkago/document/999999999", nil))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing reference = %d", missing.Code)
	}
	if _, err := store.NewDocuments(db.Pool, db.Queries()).SetPublished(db.Ctx, int64(child), false); err != nil {
		t.Fatalf("unpublish reference target: %v", err)
	}
	unpublished := httptest.NewRecorder()
	handler.ServeHTTP(unpublished, httptest.NewRequest(http.MethodGet, "http://alpha.example/_tonkago/document/"+itoa(child), nil))
	if unpublished.Code != http.StatusNotFound {
		t.Fatalf("unpublished reference = %d", unpublished.Code)
	}
	serve("http://unknown.example/anything", "alpha-home")
	code, body = apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/sites/"+itoa(secondSite), token,
		map[string]any{"is_default": true})
	if code != http.StatusOK {
		t.Fatalf("set default = %d: %v", code, body)
	}
	serve("http://unknown.example/anything", "beta-home")
	code, body = apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/sites/"+itoa(secondSite), token,
		map[string]any{"domains": []string{"alpha.example"}})
	if code != http.StatusConflict {
		t.Fatalf("duplicate domain = %d: %v", code, body)
	}
	serve("http://beta.example/", "beta-home")
	code, body = apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/sites/"+itoa(secondSite), token,
		map[string]any{"is_default": false})
	if code != http.StatusOK {
		t.Fatalf("clear default = %d: %v", code, body)
	}
	serve("http://unknown.example/", "alpha-home")
	code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents/reorder", token,
		map[string]any{"parent_id": nil, "ids": []int{second, first}})
	if code != http.StatusNoContent {
		t.Fatalf("reorder = %d: %v", code, body)
	}
	serve("http://unknown.example/", "beta-home")
	code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/sites", token,
		map[string]any{"root_document_id": second, "domains": []string{"another.example"}})
	if code != http.StatusConflict {
		t.Fatalf("duplicate home = %d: %v", code, body)
	}
	code, body = apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/sites/"+itoa(secondSite), token,
		map[string]any{"domains": []string{"https://invalid.example/path"}})
	if code != http.StatusBadRequest {
		t.Fatalf("invalid domain = %d: %v", code, body)
	}
	serve("http://beta.example/", "beta-home")
	sites := store.NewDocuments(db.Pool, db.Queries())
	stale, err := sites.GetSite(db.Ctx, int64(secondSite))
	if err != nil {
		t.Fatal(err)
	}
	code, body = apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/sites/"+itoa(secondSite), token,
		map[string]any{"is_default": true, "error_document_id": first})
	if code != http.StatusOK {
		t.Fatalf("update site = %d: %v", code, body)
	}
	if _, err := sites.UpdateSite(db.Ctx, *stale); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("stale site update = %v", err)
	}
	code, body = apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/sites/"+itoa(secondSite), token,
		map[string]any{"error_document_id": nil})
	if code != http.StatusOK || apiMap(t, body)["error_document_id"] != nil {
		t.Fatalf("clear error document = %d: %v", code, body)
	}
}
