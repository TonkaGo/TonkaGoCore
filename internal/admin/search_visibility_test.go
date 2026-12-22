package admin_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/search"
)

// fakeIndex matches the term against path and title.
type fakeIndex struct{ hits []search.Hit }

func (f *fakeIndex) Index(context.Context, search.Element) error { return nil }
func (f *fakeIndex) Remove(context.Context, string, int64) error { return nil }
func (f *fakeIndex) Clear(context.Context) error                 { return nil }
func (f *fakeIndex) Ping(context.Context) error                  { return nil }
func (f *fakeIndex) Search(_ context.Context, query search.Query) (search.Result, error) {
	matches := []search.Hit{}
	for _, hit := range f.hits {
		if strings.Contains(hit.Title, query.Term) {
			matches = append(matches, hit)
		}
	}
	first := min(max(query.Offset, 0), len(matches))
	last := min(first+query.Limit, len(matches))
	return search.Result{Hits: append([]search.Hit{}, matches[first:last]...), Total: len(matches), Limit: query.Limit}, nil
}

// A restricted user must not learn from total or paging that a term
// matches an element outside the workspace.
func TestGlobalSearchHidesForeignMatches(t *testing.T) {
	_, auth, db, state := testState(t)
	index := &fakeIndex{}
	state.Search = search.NewService(index)
	templates, err := render.LoadTemplateEngine(nil, "./does-not-exist")
	if err != nil {
		t.Fatal(err)
	}
	handler := admin.Router(state, render.NewThemeResolverFromEngine(templates))
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	guest, err := auth.CreateUser(db.Ctx, "guest", "guest@example.com", "Korrekt-Pferd-42-Batterie!", "Guest", false)
	if err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	create := func(key string, parent int) int64 {
		code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{
			"site_id": 1, "parent_id": parent, "key": key, "type": "document"})
		if code != http.StatusCreated {
			t.Fatalf("create %s = %d, %v", key, code, body)
		}
		return int64(apiMap(t, body)["id"].(float64))
	}
	secretFolder, openFolder := create("secret", 1), create("open", 1)
	for _, key := range []string{"a", "b", "c"} {
		index.hits = append(index.hits, search.Hit{Kind: "document", ID: create(key, int(secretFolder)), Title: "merger " + key})
	}
	visible := create("news", int(openFolder))
	index.hits = append(index.hits, search.Hit{Kind: "document", ID: visible, Title: "mixed news"},
		search.Hit{Kind: "document", ID: secretFolder, Title: "mixed secret"})

	code, role := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/roles", token, map[string]any{
		"name": "open", "permissions": []string{},
		"workspaces": []map[string]any{{"element_type": "document", "path_prefix": "/open", "can_list": true, "can_view": true}},
	})
	if code != http.StatusCreated {
		t.Fatalf("role = %d, %v", code, role)
	}
	roleID := int(apiMap(t, role)["id"].(float64))
	if code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/users/"+itoa(int(guest.ID))+"/roles/"+itoa(roleID), token, nil); code != http.StatusOK {
		t.Fatalf("assign = %d, %v", code, body)
	}
	guestCookies, _ := loginAs(t, handler, "guest", "Korrekt-Pferd-42-Batterie!")
	find := func(query string) (float64, int) {
		code, body := apiRequest(t, handler, guestCookies, http.MethodGet, "/admin/api/v1/search/index?"+query, "", nil)
		if code != http.StatusOK {
			t.Fatalf("search %s = %d, %v", query, code, body)
		}
		result := apiMap(t, body)
		hits, _ := result["hits"].([]any)
		return result["total"].(float64), len(hits)
	}
	for _, paging := range []string{"", "&per_page=1", "&per_page=1&page=2", "&per_page=3"} {
		hiddenTotal, hidden := find("q=merger" + paging)
		missingTotal, missing := find("q=nothing" + paging)
		if hiddenTotal != missingTotal || hidden != 0 || missing != 0 {
			t.Fatalf("paging %q: hidden match total %v/%d, no match %v/%d", paging, hiddenTotal, hidden, missingTotal, missing)
		}
	}
	if total, hits := find("q=m&per_page=1"); total != 1 || hits != 1 {
		t.Fatalf("visible hit behind hidden ones: total %v, hits %d", total, hits)
	}
}
