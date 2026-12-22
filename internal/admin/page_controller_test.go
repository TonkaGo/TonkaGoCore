package admin_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/cache"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
	"github.com/TonkaGo/TonkaGoCore/site"
)

func TestPageControllerPublicAndPreview(t *testing.T) {
	_, auth, db, state := testState(t)
	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/layout.html":            &fstest.MapFile{Data: []byte(`{{ template "content" . }}`)},
		"site/documents/default.html": &fstest.MapFile{Data: []byte(`{{ define "content" }}{{ .Controller.Value }}{{ end }}`)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	var requests []site.DocumentRequest
	state.DocumentControllers, err = site.NewRegistry([]site.Registration{{
		Template: "site/documents/default.html",
		Controller: func(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
			requests = append(requests, request)
			if request.Objects == nil {
				return nil, errors.New("object reader unavailable")
			}
			if _, err := request.Objects.List(ctx, site.ObjectFilter{ClassKey: "missing"}); err != nil {
				return nil, err
			}
			if request.Query.Get("fail") == "1" {
				return nil, errors.New("controller failed")
			}
			if request.Preview {
				return map[string]any{"Value": "preview"}, nil
			}
			if request.Query.Get("value") == "" {
				return map[string]any{"Value": strconv.Itoa(len(requests))}, nil
			}
			return map[string]any{"Value": request.Query.Get("value")}, nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	state.Cache = cache.NewMemory()
	state.Config.SSRCacheTTL = 60
	adminHandler := admin.Router(state, render.NewThemeResolverFromEngine(templates))
	handler := http.NewServeMux()
	handler.Handle("/admin/", adminHandler)
	handler.Handle("/", web.Router(state, render.NewThemeResolverFromEngine(templates)))
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookie, token := loggedInAPISession(t, handler)
	code, body := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents", token,
		map[string]any{"site_id": 1, "parent_id": 1, "key": "controller-page", "type": "document", "language": "de"})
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
		map[string]any{"root_document_id": id, "domains": []string{"controller.example"}})
	if code != http.StatusOK {
		t.Fatalf("site = %d: %v", code, body)
	}
	if err := state.Cache.Set(db.Ctx, "ssr:controller.example:/", "stale", time.Minute, "ssr"); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"1", "2"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://controller.example/", nil))
		if recorder.Code != http.StatusOK || recorder.Body.String() != value || recorder.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("uncached = %d, %q, cache %q", recorder.Code, recorder.Body.String(), recorder.Header().Get("Cache-Control"))
		}
	}
	for _, value := range []string{"first", "second"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://controller.example/?value="+value, nil))
		if recorder.Code != http.StatusOK || recorder.Body.String() != value || recorder.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("public = %d, %q, cache %q", recorder.Code, recorder.Body.String(), recorder.Header().Get("Cache-Control"))
		}
	}
	failed := httptest.NewRecorder()
	handler.ServeHTTP(failed, httptest.NewRequest(http.MethodGet, "http://controller.example/?fail=1", nil))
	if failed.Code != http.StatusInternalServerError {
		t.Fatalf("controller error = %d", failed.Code)
	}
	anonymous := httptest.NewRecorder()
	handler.ServeHTTP(anonymous, httptest.NewRequest(http.MethodGet, "/admin/api/v1/documents/"+itoa(id)+"/preview", nil))
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous preview = %d", anonymous.Code)
	}
	preview := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/admin/api/v1/documents/"+itoa(id)+"/preview", nil)
	request.Header.Set("Cookie", cookie)
	handler.ServeHTTP(preview, request)
	if preview.Code != http.StatusOK || !strings.Contains(preview.Body.String(), "preview") {
		t.Fatalf("preview = %d, %q", preview.Code, preview.Body.String())
	}
	if len(requests) != 6 || requests[0].DocumentID != int64(id) || requests[0].Language != "de" || !requests[5].Preview {
		t.Fatalf("requests = %#v", requests)
	}
}
