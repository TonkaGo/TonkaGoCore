package admin_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
)

func TestMaintenanceLocksVisitorsOnly(t *testing.T) {
	const api, password = "/admin/api/v1/maintenance", "Korrekt-Pferd-42-Batterie!"
	adminHandler, auth, db, state := testState(t)
	templates, err := render.LoadTemplateEngine(testSiteTheme(), "")
	if err != nil {
		t.Fatal(err)
	}
	state.MaintenanceBypass = admin.MaintenanceBypass(state)
	handler := http.NewServeMux()
	handler.Handle("/admin/", adminHandler)
	handler.Handle("/", web.Router(state, render.NewThemeResolverFromEngine(templates)))
	for _, name := range []string{"admin", "editor", "guest"} {
		if _, err := auth.CreateUser(db.Ctx, name, name+"@example.com", password, name, name == "admin"); err != nil {
			t.Fatal(err)
		}
	}
	cookie, token := loggedInAPISession(t, handler)
	code, page := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents", token,
		map[string]any{"site_id": 1, "parent_id": 1, "key": "home", "type": "document", "language": "de"})
	if code != http.StatusCreated {
		t.Fatalf("create page = %d: %v", code, page)
	}
	home := int(apiMap(t, page)["id"].(float64))
	if code, body := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents/"+itoa(home)+"/publish", token,
		map[string]any{"editables": []any{}}); code != http.StatusOK {
		t.Fatalf("publish = %d: %v", code, body)
	}
	if code, body := apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/sites/1", token,
		map[string]any{"root_document_id": home, "domains": []string{"alpha.example"}}); code != http.StatusOK {
		t.Fatalf("site = %d: %v", code, body)
	}
	code, role := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/roles", token, map[string]any{
		"name": "Editor", "permissions": []string{},
		"workspaces": []map[string]any{{"element_type": "document", "path_prefix": "/home", "can_list": true, "can_view": true}},
	})
	if code != http.StatusCreated {
		t.Fatalf("role = %d: %v", code, role)
	}
	if code, body := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/users/2/roles/"+itoa(int(apiMap(t, role)["id"].(float64))), token, nil); code >= 300 {
		t.Fatalf("assign = %d: %v", code, body)
	}
	editor, editorToken := loginAs(t, handler, "editor", password)
	guest, _ := loginAs(t, handler, "guest", password)

	visit := func(method, path, cookie string) *httptest.ResponseRecorder {
		request, recorder := httptest.NewRequest(method, "http://alpha.example"+path, nil), httptest.NewRecorder()
		if cookie != "" {
			request.Header.Set("Cookie", cookie)
		}
		handler.ServeHTTP(recorder, request)
		return recorder
	}
	// The page is in the shared cache before the lock.
	for range 2 {
		if got := visit(http.MethodGet, "/", ""); got.Code != http.StatusOK {
			t.Fatalf("open = %d", got.Code)
		}
	}

	lock := map[string]any{"site_id": 1, "enabled": true, "texts": map[string]any{"de": map[string]any{"title": "Umbau", "text": "Bis bald"}}}
	for name, test := range map[string]struct {
		cookie, token string
		want          int
	}{
		"anonymous": {"", "", http.StatusForbidden}, "no csrf": {cookie, "", http.StatusForbidden}, "editor": {editor, editorToken, http.StatusForbidden},
	} {
		if code, _ := apiRequest(t, handler, test.cookie, http.MethodPut, api, test.token, lock); code != test.want {
			t.Errorf("%s = %d, want %d", name, code, test.want)
		}
	}
	if code, _ := apiRequest(t, handler, "", http.MethodGet, api, "", nil); code != http.StatusUnauthorized {
		t.Errorf("anonymous read = %d", code)
	}
	if code, _ := apiRequest(t, handler, cookie, http.MethodPut, api, token, map[string]any{"site_id": 99, "enabled": true}); code != http.StatusNotFound {
		t.Errorf("unknown website = %d", code)
	}
	if code, body := apiRequest(t, handler, cookie, http.MethodPut, api, token, lock); code != http.StatusNoContent {
		t.Fatalf("lock = %d: %v", code, body)
	}

	for name, test := range map[string]struct {
		method, path, cookie string
		want                 int
	}{
		"visitor":        {http.MethodGet, "/", "", 503},
		"missing page":   {http.MethodGet, "/nothing", "", 503},
		"form":           {http.MethodPost, "/", "", 503},
		"search":         {http.MethodGet, "/search?q=a", "", 503},
		"sitemap":        {http.MethodGet, "/sitemap.xml", "", 503},
		"health":         {http.MethodGet, "/healthz", "", 200},
		"robots":         {http.MethodGet, "/robots.txt", "", 200},
		"administrator":  {http.MethodGet, "/", cookie, 200},
		"editor":         {http.MethodGet, "/", editor, 200},
		"without rights": {http.MethodGet, "/", guest, 503},
		"forged session": {http.MethodGet, "/", "session=" + strings.Repeat("a", 43), 503},
	} {
		if got := visit(test.method, test.path, test.cookie); got.Code != test.want {
			t.Errorf("%s = %d, want %d", name, got.Code, test.want)
		}
	}
	// A page view of a signed-in user must not open the cache for visitors.
	if got := visit(http.MethodGet, "/", ""); got.Code != 503 || !strings.Contains(got.Body.String(), "Umbau") || got.Header().Get("Set-Cookie") != "" {
		t.Errorf("visitor after a signed-in user = %d %s", got.Code, got.Body)
	}
	code, rows := apiRequest(t, handler, editor, http.MethodGet, api, "", nil)
	list, _ := rows.([]any)
	if code != http.StatusOK || len(list) != 2 || apiMap(t, list[1])["enabled"] != true || apiMap(t, list[1])["editable"] != false {
		t.Errorf("list = %d %v", code, rows)
	}

	lock["enabled"] = false
	if code, _ := apiRequest(t, handler, cookie, http.MethodPut, api, token, lock); code != http.StatusNoContent {
		t.Fatalf("open = %d", code)
	}
	if got := visit(http.MethodGet, "/", ""); got.Code != http.StatusOK {
		t.Errorf("after opening = %d", got.Code)
	}
}
