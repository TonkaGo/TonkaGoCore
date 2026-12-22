package admin_test

import (
	"context"
	"github.com/TonkaGo/TonkaGoCore/site"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/cache"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
)

func TestTranslationPublicRenderAndCacheInvalidation(t *testing.T) {
	_, auth, db, state := testState(t)
	renders := 0
	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/layout.html":            &fstest.MapFile{Data: []byte(`{{ countRender }}{{ template "content" . }}`)},
		"site/documents/default.html": &fstest.MapFile{Data: []byte(`{{ define "content" }}{{ .Doc.Translation.Translate "Keine Bilder gewählt." "shop" }}{{ end }}`)},
	}, "", render.WithFuncs(template.FuncMap{"countRender": func() string { renders++; return "" }}))
	if err != nil {
		t.Fatal(err)
	}
	// The same template is dynamic on a different site only.
	state.DocumentControllers, err = site.NewRegistry([]site.Registration{{
		SiteKey: "other", Template: "site/documents/default.html",
		Controller: func(context.Context, site.DocumentRequest) (map[string]any, error) {
			t.Fatal("wrong site controller")
			return nil, nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	state.Cache = cache.NewMemory()
	t.Cleanup(func() { _ = state.Cache.Close() })
	state.Config.SSRCacheTTL = 60
	handler := http.NewServeMux()
	handler.Handle("/admin/", admin.Router(state, render.NewThemeResolverFromEngine(templates)))
	handler.Handle("/", web.Router(state, render.NewThemeResolverFromEngine(templates)))
	if _, err := auth.CreateUser(t.Context(), "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookie, token := loggedInAPISession(t, handler)
	code, body := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents", token,
		map[string]any{"site_id": 1, "parent_id": 1, "key": "translation-page", "type": "document", "language": "de"})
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
		map[string]any{"root_document_id": id, "domains": []string{"translation.example", "alias.example"}})
	if code != http.StatusOK {
		t.Fatalf("site = %d: %v", code, body)
	}
	renderPage := func() string {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://translation.example/", nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("page = %d: %s", recorder.Code, recorder.Body.String())
		}
		return recorder.Body.String()
	}
	checkCache := func(host, query, header, value, want, policy string) {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://"+host+"/"+query, nil)
		if header != "" {
			req.Header.Set(header, value)
		}
		handler.ServeHTTP(rec, req)
		if rec.Code != 200 || rec.Header().Get("X-Tonkago-Cache") != want || rec.Header().Get("Cache-Control") != policy {
			t.Fatalf("%s %s %s: status %d, headers %v", host, query, header, rec.Code, rec.Header())
		}
	}
	// Public rendering no longer records missing keys (recording is
	// an authenticated-preview feature): the page shows the key as
	// fallback text, but no translation row is registered.
	if got := renderPage(); !strings.Contains(got, "Keine Bilder gewählt.") {
		t.Fatalf("initial = %q", got)
	}
	const public = "public, max-age=60"
	checkCache("translation.example", "", "", "", "hit", public)
	if renders != 1 {
		t.Fatalf("expected one template execution, got %d", renders)
	}
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO sites(key,name,default_language) VALUES ('extra','Extra','de')`); err != nil {
		t.Fatal(err)
	}
	checkCache("translation.example", "", "", "", "", public)
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO documents(site_id,key,path,type,published) SELECT id,'other','/other','document',true FROM sites WHERE key='extra'`); err != nil {
		t.Fatal(err)
	}
	checkCache("translation.example", "", "", "", "hit", public)
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO documents(site_id,key,path,type,published) VALUES(1,'child','/child','document',true)`); err != nil {
		t.Fatal(err)
	}
	checkCache("translation.example", "", "", "", "", public)
	checkCache("translation.example", "", "", "", "hit", public)
	if _, err := db.Pool.Exec(db.Ctx, `UPDATE documents SET seo_description='unrelated' WHERE path='/child'`); err != nil {
		t.Fatal(err)
	}
	checkCache("translation.example", "", "", "", "hit", public)
	endpoint := "/admin/api/v1/documents/" + itoa(id) + "/cache"
	if code, body := apiRequest(t, handler, cookie, http.MethodPost, endpoint, token, map[string]any{"action": "warm"}); code != 200 || apiMap(t, body)["stored"] != true {
		t.Fatal(code, body)
	}
	if code, body := apiRequest(t, handler, cookie, http.MethodGet, endpoint, "", nil); code != 200 || apiMap(t, body)["generated_at"] == nil {
		t.Fatal(code, body)
	}
	checkCache("translation.example", "", "", "", "hit", public)
	checkCache("alias.example", "", "", "", "", public)
	checkCache("alias.example", "", "", "", "hit", public)
	checkCache("translation.example", "?value=1", "", "", "", "no-store")
	checkCache("translation.example", "", "Authorization", "Bearer example", "", "no-store")
	checkCache("translation.example", "", "Cookie", "tonkago-flash=expired; __Host-tonkago-flash=expired", "", "no-store")
	checkCache("translation.example", "", "", "", "hit", public)
	code, body = apiRequest(t, handler, cookie, http.MethodGet, "/admin/api/v1/translations?domain=shop", "", nil)
	if code != http.StatusOK || len(body.([]any)) != 0 {
		t.Fatalf("registered = %d: %v", code, body)
	}
	code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/translations", token,
		map[string]any{"domain": "shop", "key": "Keine Bilder gewählt.", "language": "de", "text": "Keine Fotos vorhanden."})
	if code != http.StatusNoContent {
		t.Fatalf("update = %d: %v", code, body)
	}
	if got := renderPage(); !strings.Contains(got, "Keine Fotos vorhanden.") {
		t.Fatalf("updated = %q", got)
	}
}
