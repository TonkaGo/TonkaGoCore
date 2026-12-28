package admin_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
)

// A folder is never published: its address leads to the first page inside,
// also on a site that starts below the top. The preview uses the layout
// the page names with "extends".
func TestFoldersLeadToTheirFirstPage(t *testing.T) {
	_, auth, db, state := testState(t)
	user, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	theme := testSiteTheme()
	theme["site/layouts/landing.html"] = &fstest.MapFile{Data: []byte(`LANDING {{ range .Navigation }}[{{ .URL }}]{{ end }}{{ with .Doc.Tree.Documents.ByPath "/shop/work/inner/photos" }}tree {{ .URL }}{{ end }} {{ block "content" . }}{{ end }} url {{ .Doc.URL .Document.ID }}{{ .Doc.SeoHead }}`)}
	theme["site/documents/landing.html"] = &fstest.MapFile{Data: []byte(`{{ define "extends" }}site/layouts/landing.html{{ end }}{{ define "content" }}text{{ end }}`)}
	templates, err := render.LoadTemplateEngine(theme, "")
	if err != nil {
		t.Fatal(err)
	}
	handler := http.NewServeMux()
	handler.Handle("/admin/", admin.Router(state, render.NewThemeResolverFromEngine(templates)))
	handler.Handle("/", web.Router(state, render.NewThemeResolverFromEngine(templates)))
	access := core.UserAccess{IsAdmin: true}
	state.Redirects = store.NewRedirects(db.Queries())
	state.URLs = service.NewURLService(func(ctx context.Context, id int64) (*core.Site, string, error) {
		document, err := state.Documents.Get(ctx, access, id)
		if err != nil {
			return nil, "", err
		}
		site, address, _, err := state.Documents.AddressOf(ctx, document)
		return site, address, err
	}, nil)
	create := func(parent int64, key, kind, template string) core.Document {
		t.Helper()
		document, err := state.Documents.Create(db.Ctx, access, user.ID, core.NewDocument{ParentID: &parent, Key: key, Type: kind, Language: "de", Template: template})
		if err != nil {
			t.Fatal(err)
		}
		if kind != core.DocumentTypeFolder {
			if _, err := state.Documents.Publish(db.Ctx, access, user.ID, document.ID, nil); err != nil {
				t.Fatal(err)
			}
		}
		return document
	}
	shop := create(1, "shop", core.DocumentTypeDocument, "")
	work := create(shop.ID, "work", core.DocumentTypeFolder, "")
	create(work.ID, "teaser", core.DocumentTypeSnippet, "")
	inner := create(work.ID, "inner", core.DocumentTypeFolder, "")
	photos := create(inner.ID, "photos", core.DocumentTypeDocument, "site/documents/landing.html")
	create(shop.ID, "empty", core.DocumentTypeFolder, "")
	domains := []string{"shop.test"}
	if _, err := state.Documents.CreateSite(db.Ctx, access, shop.ID, service.SiteUpdate{Domains: &domains}); err != nil {
		t.Fatal(err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://shop.test"+path, nil))
		return recorder
	}
	if body := get("/").Body.String(); strings.Count(body, `<a href="/work/inner/photos">`) != 3 || strings.Contains(body, "teaser") || strings.Contains(body, "empty") {
		t.Errorf("menu = %s", body)
	}
	for _, path := range []string{"/work", "/work/inner"} {
		if response := get(path); response.Code != http.StatusFound || response.Header().Get("Location") != "/work/inner/photos" {
			t.Errorf("%s = %d %q", path, response.Code, response.Header().Get("Location"))
		}
	}
	if code := get("/empty").Code; code != http.StatusNotFound {
		t.Errorf("empty folder = %d", code)
	}
	sitemap := get("/sitemap.xml").Body.String()
	if !strings.Contains(sitemap, "/work/inner/photos</loc>") || strings.Contains(sitemap, "/work</loc>") {
		t.Errorf("sitemap = %s", sitemap)
	}

	// Visitors and the preview get the menu and the page tree of the nested
	// website, although its pages keep the stored site of their parent.
	landing := "LANDING [/work/inner/photos]tree /work/inner/photos"
	if body := get("/work/inner/photos").Body.String(); !strings.Contains(body, landing) {
		t.Errorf("page = %s", body)
	}
	address := "https://shop.test/work/inner/photos"
	if body := get("/work/inner/photos").Body.String(); !strings.Contains(body, "url "+address) || !strings.Contains(body, `rel="canonical" href="`+address+`"`) {
		t.Errorf("addresses = %s", body)
	}
	cookie, csrf := loggedInAPISession(t, handler)
	request := httptest.NewRequest(http.MethodGet, "/admin/api/v1/documents/"+itoa(int(photos.ID))+"/preview", nil)
	request.Header.Set("Cookie", cookie)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), landing) {
		t.Errorf("preview = %d %s", recorder.Code, recorder.Body.String())
	}

	// The redirect after a rename uses addresses of the website, too.
	request = httptest.NewRequest(http.MethodPost, "/admin/api/v1/documents/"+itoa(int(photos.ID))+"/rename", strings.NewReader(`{"key":"pictures"}`))
	request.Header.Set("Cookie", cookie)
	request.Header.Set("X-CSRF-Token", csrf)
	request.Header.Set("Content-Type", "application/json")
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if response := get("/work/inner/photos"); recorder.Code != http.StatusOK || response.Code != http.StatusMovedPermanently || response.Header().Get("Location") != "/work/inner/pictures" {
		t.Errorf("rename = %d %s, old address = %d %q", recorder.Code, recorder.Body.String(), response.Code, response.Header().Get("Location"))
	}
	// A new page at the old address wins over the redirect.
	create(inner.ID, "photos", core.DocumentTypeDocument, "site/documents/landing.html")
	if response := get("/work/inner/photos"); response.Code != http.StatusOK {
		t.Errorf("new page at the old address = %d %q", response.Code, response.Header().Get("Location"))
	}
}
