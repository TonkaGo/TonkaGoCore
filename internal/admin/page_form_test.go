package admin_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
	"github.com/TonkaGo/TonkaGoCore/site"
)

func TestProtectedPageForm(t *testing.T) {
	_, auth, db, state := testState(t)
	state.Config.FormRateLimit = 20
	state.Config.FormRateWindow = 60
	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/layout.html":            {Data: []byte(`{{template "content" .}}`)},
		"site/documents/default.html": {Data: []byte(`{{define "content"}}{{if .Form.Preview}}preview{{else}}<input name="_csrf" value="{{.Form.Token}}">{{index .Form.Errors "title"}} {{.Form.Values.Get "title"}}{{end}}{{end}}`)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	executions := 0
	state.DocumentControllers, err = site.NewRegistry([]site.Registration{{
		Template: "site/documents/default.html",
		Controller: func(context.Context, site.DocumentRequest) (map[string]any, error) {
			return nil, nil
		},
		Form: func(ctx context.Context, request site.DocumentFormRequest) (site.FormResult, error) {
			executions++
			if request.Values.Get("title") != "valid" {
				return site.FormResult{Errors: map[string]string{"title": "Ungültig"}}, nil
			}
			_, err := request.Objects.Create(ctx, site.NewObject{
				Key: "submitted", ClassKey: "FormEntry", Data: map[string]any{"title": "valid"},
			})
			return site.FormResult{Redirect: "/?sent=1"}, err
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	adminHandler := admin.Router(state, render.NewThemeResolverFromEngine(templates))
	handler := http.NewServeMux()
	handler.Handle("/admin/", adminHandler)
	handler.Handle("/", web.Router(state, render.NewThemeResolverFromEngine(templates)))
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.test", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookie, token := loggedInAPISession(t, handler)
	code, body := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/classes", token, map[string]any{
		"key": "FormEntry", "name": "FormEntry", "definition": map[string]any{"fields": []map[string]any{{"name": "title", "type": "input", "required": true}}},
	})
	if code != http.StatusCreated {
		t.Fatalf("class = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents", token,
		map[string]any{"site_id": 1, "parent_id": 1, "key": "form-page", "type": "document"})
	if code != http.StatusCreated {
		t.Fatalf("document = %d, %v", code, body)
	}
	id := int(apiMap(t, body)["id"].(float64))
	code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents/"+itoa(id)+"/publish", token, map[string]any{"editables": []any{}})
	if code != http.StatusOK {
		t.Fatalf("publish = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/sites/1", token,
		map[string]any{"root_document_id": id, "domains": []string{"form.example.test"}})
	if code != http.StatusOK {
		t.Fatalf("site = %d, %v", code, body)
	}
	get := httptest.NewRecorder()
	handler.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "http://form.example.test/", nil))
	matches := regexp.MustCompile(`name="_csrf" value="([^"]+)"`).FindStringSubmatch(get.Body.String())
	if get.Code != http.StatusOK || len(matches) != 2 || get.Header().Get("Cache-Control") != "no-store" || len(get.Result().Cookies()) != 1 {
		t.Fatalf("GET = %d, %q, headers %v", get.Code, get.Body.String(), get.Header())
	}
	formCookie := get.Result().Cookies()[0]
	if !formCookie.HttpOnly || formCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unsafe form cookie: %+v", formCookie)
	}
	reload := httptest.NewRecorder()
	reloadRequest := httptest.NewRequest(http.MethodGet, "http://form.example.test/", nil)
	reloadRequest.AddCookie(formCookie)
	handler.ServeHTTP(reload, reloadRequest)
	refreshed := reload.Result().Cookies()
	if reload.Code != http.StatusOK || len(refreshed) != 1 || refreshed[0].Value != formCookie.Value || refreshed[0].MaxAge != 7200 {
		t.Fatalf("form cookie was not refreshed: %d, %+v", reload.Code, refreshed)
	}
	post := func(host string, values url.Values, addCookie bool) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, host, strings.NewReader(values.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if addCookie {
			request.AddCookie(formCookie)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	for _, response := range []*httptest.ResponseRecorder{
		post("http://form.example.test/", url.Values{"_csrf": {matches[1]}, "title": {"valid"}}, false),
		post("http://form.example.test/", url.Values{"_csrf": {"wrong"}, "title": {"valid"}}, true),
		post("http://other.example.test/", url.Values{"_csrf": {matches[1]}, "title": {"valid"}}, true),
	} {
		if response.Code != http.StatusForbidden {
			t.Fatalf("invalid CSRF = %d", response.Code)
		}
	}
	invalid := post("http://form.example.test/", url.Values{"_csrf": {matches[1]}, "title": {"<script>"}}, true)
	if invalid.Code != http.StatusUnprocessableEntity || !strings.Contains(invalid.Body.String(), "Ungültig") ||
		strings.Contains(invalid.Body.String(), "<script>") || !strings.Contains(invalid.Body.String(), "&lt;script&gt;") {
		t.Fatalf("validation response = %d, %q", invalid.Code, invalid.Body.String())
	}
	prefix := "_csrf=" + matches[1] + "&title="
	for _, tt := range []struct {
		size int
		want int
	}{{64 * 1024, http.StatusUnprocessableEntity}, {64*1024 + 1, http.StatusRequestEntityTooLarge}} {
		request := httptest.NewRequest(http.MethodPost, "http://form.example.test/", strings.NewReader(prefix+strings.Repeat("x", tt.size-len(prefix))))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.AddCookie(formCookie)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != tt.want {
			t.Fatalf("form size %d: status %d, want %d", tt.size, response.Code, tt.want)
		}
	}
	valid := post("http://form.example.test/", url.Values{"_csrf": {matches[1]}, "title": {"valid"}}, true)
	if valid.Code != http.StatusSeeOther || valid.Header().Get("Location") != "/?sent=1" {
		t.Fatalf("submission = %d, %q", valid.Code, valid.Body.String())
	}
	object, err := state.Objects.GetByPath(db.Ctx, core.UserAccess{IsAdmin: true}, "/submitted")
	if err != nil || object == nil {
		t.Fatalf("created object = %v, %v", object, err)
	}
	history, err := state.Objects.History(db.Ctx, core.UserAccess{IsAdmin: true}, object.ID)
	if err != nil || len(history) != 1 || history[0].ActorKind == nil || *history[0].ActorKind != "system" {
		t.Fatalf("history = %v, %v", history, err)
	}
	preview := httptest.NewRecorder()
	previewRequest := httptest.NewRequest(http.MethodGet, "/admin/api/v1/documents/"+itoa(id)+"/preview", nil)
	previewRequest.Header.Set("Cookie", cookie)
	handler.ServeHTTP(preview, previewRequest)
	if preview.Code != http.StatusOK || preview.Body.String() != "preview" || executions != 3 {
		t.Fatalf("preview = %d, %q; executions = %d", preview.Code, preview.Body.String(), executions)
	}
	for i := 0; i < 15; i++ {
		post("http://form.example.test/", url.Values{"_csrf": {"wrong"}}, true)
	}
	limited := post("http://form.example.test/", url.Values{"_csrf": {matches[1]}, "title": {"valid"}}, true)
	if limited.Code != http.StatusTooManyRequests || limited.Header().Get("Retry-After") == "" || executions != 3 {
		t.Fatalf("rate limit = %d, executions %d", limited.Code, executions)
	}
}
