package admin_test

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/storage"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
)

func TestStaticPageGeneration(t *testing.T) {
	_, auth, db, state := testState(t)
	renders := 0
	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/layout.html":            &fstest.MapFile{Data: []byte(`{{ countRender }}{{ template "content" . }}{{ with .Doc.Tree.Objects.ByPath "/offers" }}{{ .Key }}{{ end }}{{ with .Doc.Property "teaser" }}{{ .Data }}{{ end }}`)},
		"site/documents/default.html": &fstest.MapFile{Data: []byte(`{{ define "content" }}STATICOK{{ end }}`)},
	}, "", render.WithFuncs(template.FuncMap{"countRender": func() string { renders++; return "" }}))
	if err != nil {
		t.Fatal(err)
	}
	staticStore, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	state.StaticPages = staticStore
	q := db.Queries()
	state.ElementExtras = service.NewElementExtrasService(store.NewElementExtras(q, store.NewDocuments(db.Pool, q), store.NewAssets(db.Pool, q), store.NewObjects(db.Pool, q)), nil)
	handler := http.NewServeMux()
	handler.Handle("/admin/", admin.Router(state, render.NewThemeResolverFromEngine(templates)))
	handler.Handle("/", web.Router(state, render.NewThemeResolverFromEngine(templates)))
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookie, token := loggedInAPISession(t, handler)
	code, body := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents", token,
		map[string]any{"site_id": 1, "parent_id": 1, "key": "static-page", "type": "document", "language": "de"})
	if code != http.StatusCreated {
		t.Fatalf("create = %d: %v", code, body)
	}
	id := int(apiMap(t, body)["id"].(float64))

	settings := func(extra map[string]any) (int, map[string]any) {
		payload := map[string]any{"template": "site/documents/default.html", "language": "de"}
		for k, v := range extra {
			payload[k] = v
		}
		code, body := apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/documents/"+itoa(id)+"/settings", token, payload)
		return code, apiMap(t, body)
	}
	// Negative lifetime is rejected.
	if code, body := settings(map[string]any{"static_enabled": true, "static_lifetime_minutes": -5}); code != http.StatusBadRequest {
		t.Fatalf("negative lifetime = %d: %v, want 400", code, body)
	}
	// Enable static generation, then publish.
	if code, body := settings(map[string]any{"static_enabled": true, "static_lifetime_minutes": 60}); code != http.StatusOK {
		t.Fatalf("enable static = %d: %v", code, body)
	}
	code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents/"+itoa(id)+"/publish", token,
		map[string]any{"editables": []any{}})
	if code != http.StatusOK {
		t.Fatalf("publish = %d: %v", code, body)
	}
	code, body = apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/sites/1", token,
		map[string]any{"root_document_id": id, "domains": []string{"static.example"}})
	if code != http.StatusOK {
		t.Fatalf("site = %d: %v", code, body)
	}

	var cacheStatus string
	getPublic := func() (int, string) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://static.example/", nil))
		cacheStatus = rec.Header().Get("X-Tonkago-Cache")
		return rec.Code, rec.Body.String()
	}
	stamp := func() any {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/admin/api/v1/documents/"+itoa(id), nil)
		req.Header.Set("Cookie", cookie)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("get document = %d: %s", rec.Code, rec.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode document: %v", err)
		}
		return payload["static_generated_at"]
	}

	endpoint := "/admin/api/v1/documents/" + itoa(id) + "/cache"
	if code, body := apiRequest(t, handler, cookie, http.MethodGet, endpoint, "", nil); code != 200 || apiMap(t, body)["mode"] != "static" || apiMap(t, body)["can_page"] != true {
		t.Fatal(code, body)
	}
	if code, _ := apiRequest(t, handler, cookie, http.MethodPost, endpoint, "", map[string]any{"action": "site"}); code != 403 {
		t.Fatal("missing CSRF", code)
	}
	if code, _ := apiRequest(t, handler, cookie, http.MethodPost, endpoint, token, map[string]any{"action": "other"}); code != 400 {
		t.Fatal("invalid action", code)
	}
	// First public request renders dynamically and stores the static file.
	if code, body := getPublic(); code != http.StatusOK || body != "STATICOK" {
		t.Fatalf("first render = %d, %q; want STATICOK", code, body)
	}
	if stamp() == nil {
		t.Fatal("static_generated_at must be set after first render")
	}
	// Second request serves the stored rendering (still 200 + content).
	if code, body := getPublic(); code != http.StatusOK || body != "STATICOK" {
		t.Fatalf("static render = %d, %q; want STATICOK", code, body)
	}
	if cacheStatus != "static-hit" {
		t.Fatalf("expected static hit, got %q", cacheStatus)
	}
	if renders != 1 {
		t.Fatalf("expected one template execution, got %d", renders)
	}
	for _, action := range []string{"clear", "site", "warm"} {
		code, body := apiRequest(t, handler, cookie, http.MethodPost, endpoint, token, map[string]any{"action": action})
		if code != 200 || apiMap(t, body)["stored"] != (action == "warm") {
			t.Fatalf("%s: %d %v", action, code, body)
		}
		if code, text := getPublic(); code != 200 || text != "STATICOK" || (cacheStatus == "static-hit") != (action == "warm") {
			t.Fatal(action, code, text, cacheStatus)
		}
	}
	change := func(sql string) {
		if _, err := db.Pool.Exec(db.Ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	change("INSERT INTO element_properties(element_kind,element_id,key,type,data) VALUES ('asset',999,'teaser','text','Unrelated')")
	if _, body := getPublic(); body != "STATICOK" || cacheStatus != "static-hit" {
		t.Fatal("unrelated property evicted static page", body, cacheStatus)
	}
	change("INSERT INTO element_properties(element_kind,element_id,key,type,data) VALUES ('document'," + itoa(id) + ",'teaser','text','New')")
	if _, body := getPublic(); body != "STATICOKNew" || cacheStatus != "" {
		t.Fatal("property not refreshed", body, cacheStatus)
	}
	change("DELETE FROM element_properties WHERE element_id=" + itoa(id) + " AND key='teaser'")
	if _, body := getPublic(); body != "STATICOK" || cacheStatus != "" {
		t.Fatal("property removal not refreshed", body, cacheStatus)
	}
	change("INSERT INTO assets(filename,path,type) VALUES('unrelated','/unrelated','folder')")
	if _, body := getPublic(); body != "STATICOK" || cacheStatus != "static-hit" {
		t.Fatal("unrelated asset evicted static page", body, cacheStatus)
	}
	change("INSERT INTO objects(key,path,type,published) VALUES('offers','/offers','folder',true)")
	if _, body := getPublic(); body != "STATICOKoffers" || cacheStatus != "" {
		t.Fatal("new object not rendered", body, cacheStatus)
	}
	if _, body := getPublic(); body != "STATICOKoffers" || cacheStatus != "static-hit" {
		t.Fatal("replacement not reused", body, cacheStatus)
	}
	change("DELETE FROM objects WHERE path='/offers'")
	if _, body := getPublic(); body != "STATICOK" || cacheStatus != "" {
		t.Fatal("deleted object still rendered", body, cacheStatus)
	}
	for _, url := range []string{"http://static.example/?filter=abc", "http://static.example/"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, url, nil)
		if req.URL.RawQuery == "" {
			req.Header.Set("Authorization", "Bearer example")
		}
		handler.ServeHTTP(rec, req)
		if rec.Header().Get("X-Tonkago-Cache") != "" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(rec.Header())
		}
	}
	// Re-publishing invalidates the stamp; the next request regenerates.
	code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents/"+itoa(id)+"/publish", token,
		map[string]any{"editables": []any{}})
	if code != http.StatusOK {
		t.Fatalf("republish = %d: %v", code, body)
	}
	if stamp() != nil {
		t.Fatal("static_generated_at must be cleared by publish")
	}
	if code, body := getPublic(); code != http.StatusOK || body != "STATICOK" {
		t.Fatalf("regenerated render = %d, %q; want STATICOK", code, body)
	}
	if stamp() == nil {
		t.Fatal("static_generated_at must be set again after regeneration")
	}
	// A slow request that loaded the page before the publish stores its
	// old rendering last: it must not be served.
	if err := staticStore.SaveKey(t.Context(), "static-pages/"+itoa(id)+".html", strings.NewReader("<!-- revision 1 -->\nOLD")); err != nil {
		t.Fatal(err)
	}
	if code, body := getPublic(); code != http.StatusOK || body != "STATICOK" {
		t.Fatalf("late old rendering = %d, %q; want STATICOK", code, body)
	}
}
