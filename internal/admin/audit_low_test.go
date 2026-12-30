package admin_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/search"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
)

// A website at the top page reaches the pages of the websites below it: it
// must respect their maintenance lock, and its search must not list them.
func TestTopWebsiteAndWebsitesBelow(t *testing.T) {
	admin, auth, db, state := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	templates, err := render.LoadTemplateEngine(testSiteTheme(), "")
	if err != nil {
		t.Fatal(err)
	}
	index := &fakeIndex{}
	state.Search = search.NewService(index)
	handler := web.Router(state, render.NewThemeResolverFromEngine(templates))
	cookie, token := loggedInAPISession(t, admin)
	page := func(key, kind string, parent int64) int64 {
		code, body := apiRequest(t, admin, cookie, http.MethodPost, "/admin/api/v1/documents", token,
			map[string]any{"site_id": 1, "parent_id": parent, "key": key, "type": kind, "language": "de"})
		if code != http.StatusCreated {
			t.Fatalf("create %s = %d: %v", key, code, body)
		}
		id := int64(apiMap(t, body)["id"].(float64))
		if _, err := db.Pool.Exec(db.Ctx, `UPDATE documents SET published = true WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
		index.hits = append(index.hits, search.Hit{Kind: "document", ID: id, Title: "needle " + key, Path: "/stale"})
		return id
	}
	mail, snippet, below := page("mail", "email", 1), page("snip", "snippet", 1), page("below", "document", 1)
	_, _, _ = mail, snippet, page("inner", "document", below)
	page("own", "document", 1)

	access, top := core.UserAccess{IsAdmin: true}, int64(1)
	topHost, belowHost := []string{"top.example"}, []string{"below.example"}
	if _, err := state.Documents.UpdateSite(db.Ctx, access, 1, service.SiteUpdate{RootDocumentID: &top, Domains: &topHost}); err != nil {
		t.Fatal(err)
	}
	other, err := state.Documents.CreateSite(db.Ctx, access, below, service.SiteUpdate{Domains: &belowHost})
	if err != nil {
		t.Fatal(err)
	}
	get := func(address string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, address, nil))
		return recorder
	}

	for host, want := range map[string][]string{"top.example": {"/own"}, "below.example": {"/below", "/below/inner"}} {
		body := get("http://" + host + "/search?kinds=document&q=needle").Body.String()
		for _, path := range []string{"/own", "/below", "/below/inner", "/mail", "/snip", "/stale"} {
			listed := strings.Contains(body, `"path":"`+path+`"`)
			expected := false
			for _, entry := range want {
				expected = expected || entry == path
			}
			if listed != expected {
				t.Errorf("%s lists %s = %v, want %v: %s", host, path, listed, expected, body)
			}
		}
	}

	if got := get("http://top.example/below/inner"); got.Code != http.StatusOK {
		t.Fatalf("open page = %d", got.Code)
	}
	if code, body := apiRequest(t, admin, cookie, http.MethodPut, "/admin/api/v1/maintenance", token,
		map[string]any{"site_id": other.ID, "enabled": true}); code != http.StatusNoContent {
		t.Fatalf("lock = %d: %v", code, body)
	}
	for address, want := range map[string]int{
		"http://below.example/inner": 503, "http://top.example/below/inner": 503, "http://top.example/below": 503, "http://top.example/own": 200,
	} {
		if got := get(address); got.Code != want {
			t.Errorf("%s = %d, want %d", address, got.Code, want)
		}
	}
}
