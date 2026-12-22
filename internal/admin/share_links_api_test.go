package admin_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// in is the end of a link some days ahead.
func in(days int) time.Time { return time.Now().AddDate(0, 0, days) }

func TestShareLinks(t *testing.T) {
	handler, auth, db, state := testState(t)
	const password = "Korrekt-Pferd-42-Batterie!"
	owner, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", password, "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	const api = "/admin/api/v1"
	cookies, token := loggedInAPISession(t, handler)
	call := func(method, path string, body any, want int) map[string]any {
		t.Helper()
		code, result := apiRequest(t, handler, cookies, method, api+path, token, body)
		if code != want {
			t.Fatalf("%s %s = %d, want %d: %v", method, path, code, want, result)
		}
		if result == nil {
			return nil
		}
		return apiMap(t, result)
	}
	access := core.UserAccess{IsAdmin: true, UserID: owner.ID}
	upload := func(name string) int64 {
		t.Helper()
		asset, err := state.Assets.Upload(db.Ctx, access, owner.ID, nil, name, strings.NewReader("content of /"+name))
		if err != nil {
			t.Fatal(err)
		}
		return asset.ID
	}
	file, other := upload("offer.txt"), upload("secret.txt")
	created, err := state.Assets.CreateFolder(db.Ctx, access, owner.ID, nil, "folder")
	if err != nil {
		t.Fatal(err)
	}
	folder := created.ID
	// The page shows the address of a file through its controller.
	state.DocumentControllers, err = site.NewRegistry([]site.Registration{{
		Template: "site/documents/default.html",
		Controller: func(_ context.Context, request site.DocumentRequest) (map[string]any, error) {
			return map[string]any{"File": request.AssetLink(fmt.Sprint(file), "content"), "Preview": request.Preview}, nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/layout.html":            &fstest.MapFile{Data: []byte(`{{ template "content" . }}`)},
		"site/documents/default.html": &fstest.MapFile{Data: []byte(`{{ define "content" }}page {{ .Document.Path }} {{ .Controller.Preview }} <a href="{{ .Controller.File }}">{{ end }}`)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}

	public := admin.ShareRouter(state, render.NewThemeResolverFromEngine(templates))
	visit := func(method, path string, form url.Values, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if cookie != nil {
			request.AddCookie(cookie)
		}
		recorder := httptest.NewRecorder()
		public.ServeHTTP(recorder, request)
		if recorder.Header().Get("Referrer-Policy") != "no-referrer" || !strings.Contains(recorder.Header().Get("X-Robots-Tag"), "noindex") {
			t.Fatalf("%s %s headers = %v", method, path, recorder.Header())
		}
		return recorder
	}
	links := fmt.Sprintf("/assets/%d/share-links", file)

	for name, body := range map[string]map[string]any{
		"no end": {}, "past": {"expires_at": time.Now().Add(-time.Minute)}, "too long": {"expires_at": in(92)}, "no date": {"expires_at": "tomorrow"}, "short password": {"expires_at": in(1), "password": "1234567"},
		"label": {"expires_at": in(1), "label": strings.Repeat("x", 121)},
	} {
		if code, _ := apiRequest(t, handler, cookies, http.MethodPost, api+links, token, body); code != http.StatusBadRequest {
			t.Errorf("%s = %d", name, code)
		}
	}
	call(http.MethodPost, fmt.Sprintf("/assets/%d/share-links", folder), map[string]any{"expires_at": in(1)}, http.StatusBadRequest)
	call(http.MethodPost, "/assets/99999/share-links", map[string]any{"expires_at": in(1)}, http.StatusNotFound)
	if code, _ := apiRequest(t, handler, cookies, http.MethodPost, api+links, "", map[string]any{"expires_at": in(1)}); code != http.StatusForbidden {
		t.Fatalf("without CSRF token = %d", code)
	}
	if code, _ := apiRequest(t, handler, "", http.MethodGet, api+links, "", nil); code != http.StatusUnauthorized {
		t.Fatalf("without session = %d", code)
	}

	last := call(http.MethodPost, links, map[string]any{"expires_at": in(90)}, http.StatusCreated)
	call(http.MethodDelete, fmt.Sprintf("/share-links/%v", last["id"]), nil, http.StatusNoContent)
	open := call(http.MethodPost, links, map[string]any{"expires_at": in(7), "label": "Agency"}, http.StatusCreated)
	address := open["path"].(string)
	if open["created_by"] != "admin" {
		t.Fatalf("creator = %v", open["created_by"])
	}
	if page := visit(http.MethodGet, address, nil, nil); page.Code != http.StatusOK || page.Body.String() != "content of /offer.txt" || page.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("open = %d %q", page.Code, page.Body)
	}
	listed := call(http.MethodGet, links, nil, http.StatusOK)["items"].([]any)
	entry := apiMap(t, listed[0])
	if len(listed) != 1 || entry["label"] != "Agency" || fmt.Sprint(entry["uses"]) != "1" || entry["created_by"] != "admin" || entry["path"] != nil {
		t.Fatalf("list = %v", listed)
	}
	var stored string
	if err := db.Pool.QueryRow(db.Ctx, `SELECT token_hash FROM share_links`).Scan(&stored); err != nil || strings.Contains(address, stored) {
		t.Fatalf("stored token = %q, %v", stored, err)
	}

	// A file of the page needs the signature of exactly this file and link.
	link, _, err := state.ShareLinks.Open(db.Ctx, strings.TrimPrefix(address, admin.SharePrefix))
	if err != nil {
		t.Fatal(err)
	}
	signature := state.ShareLinks.FileSignature(link, fmt.Sprint(file), "content")
	for path, want := range map[string]int{
		fmt.Sprintf("%s/file/%d/%s", address, file, signature):       http.StatusOK,
		fmt.Sprintf("%s/file/%d/%s", address, other, signature):      http.StatusNotFound,
		fmt.Sprintf("%s/file/%d/x", address, file):                   http.StatusNotFound,
		fmt.Sprintf("%s/file/%d/%s/large", address, file, signature): http.StatusNotFound,
		admin.SharePrefix + strings.Repeat("A", 43):                  http.StatusNotFound,
		admin.SharePrefix + "short":                                  http.StatusNotFound,
	} {
		if got := visit(http.MethodGet, path, nil, nil).Code; got != want {
			t.Errorf("%s = %d, want %d", path, got, want)
		}
	}

	// Password: form first, a cookie for this link afterwards.
	locked := call(http.MethodPost, links, map[string]any{"expires_at": in(1), "password": "open sesame"}, http.StatusCreated)
	lockedAddress := locked["path"].(string)
	if page := visit(http.MethodGet, lockedAddress, nil, nil); page.Code != http.StatusOK || strings.Contains(page.Body.String(), "content of") || !strings.Contains(page.Body.String(), `type="password"`) {
		t.Fatalf("locked = %d %s", page.Code, page.Body)
	}
	if page := visit(http.MethodPost, lockedAddress, url.Values{"password": {"wrong"}}, nil); page.Code != http.StatusForbidden || len(page.Result().Cookies()) != 0 {
		t.Fatalf("wrong password = %d", page.Code)
	}
	unlocked := visit(http.MethodPost, lockedAddress, url.Values{"password": {"open sesame"}}, nil)
	if unlocked.Code != http.StatusSeeOther || len(unlocked.Result().Cookies()) != 1 {
		t.Fatalf("unlock = %d", unlocked.Code)
	}
	pass := unlocked.Result().Cookies()[0]
	if !pass.HttpOnly || pass.Path != lockedAddress {
		t.Fatalf("cookie = %+v", pass)
	}
	if page := visit(http.MethodGet, lockedAddress, nil, pass); page.Body.String() != "content of /offer.txt" {
		t.Fatalf("with cookie = %d %s", page.Code, page.Body)
	}
	if page := visit(http.MethodGet, lockedAddress, nil, &http.Cookie{Name: pass.Name, Value: "x"}); strings.Contains(page.Body.String(), "content of") {
		t.Fatal("a wrong cookie opened the link")
	}
	codes := []int{}
	for range 6 {
		codes = append(codes, visit(http.MethodPost, lockedAddress, url.Values{"password": {"wrong"}}, nil).Code)
	}
	if fmt.Sprint(codes) != "[403 403 403 403 429 429]" {
		t.Fatalf("attempts = %v", codes)
	}
	if code := visit(http.MethodPost, lockedAddress, url.Values{"password": {"open sesame"}}, nil).Code; code != http.StatusTooManyRequests {
		t.Fatalf("right password while throttled = %d", code)
	}

	// A draft page: its files get addresses of the link, not of the admin API.
	document := call(http.MethodPost, "/documents", map[string]any{"site_id": 1, "parent_id": 1, "key": "draft", "type": "document", "language": "de"}, http.StatusCreated)
	pageLinks := fmt.Sprintf("/documents/%v/share-links", document["id"])
	page := call(http.MethodPost, pageLinks, map[string]any{"expires_at": in(1)}, http.StatusCreated)
	shown := visit(http.MethodGet, page["path"].(string), nil, nil)
	target := regexp.MustCompile(`href="([^"]+)"`).FindStringSubmatch(shown.Body.String())
	if shown.Code != http.StatusOK || !strings.Contains(shown.Body.String(), "page "+document["path"].(string)+" true") || target == nil || !strings.HasPrefix(target[1], page["path"].(string)+"/file/") {
		t.Fatalf("page = %d %s", shown.Code, shown.Body)
	}
	if file := visit(http.MethodGet, target[1], nil, nil); file.Body.String() != "content of /offer.txt" {
		t.Fatalf("file of the page = %d %s", file.Code, file.Body)
	}

	// Sharing needs the publish right, and the link ends with the account.
	viewer := core.UserAccess{UserID: owner.ID}
	if _, _, err := state.ShareLinks.Create(db.Ctx, viewer, owner.ID, service.NewShareLink{Kind: core.ElementAsset, ID: file, ExpiresAt: in(1)}); err == nil {
		t.Fatal("a link was created without the publish right")
	}
	if _, err := db.Pool.Exec(db.Ctx, `UPDATE users SET active = false WHERE id = $1`, owner.ID); err != nil {
		t.Fatal(err)
	}
	if code := visit(http.MethodGet, address, nil, nil).Code; code != http.StatusNotFound {
		t.Fatalf("link of a disabled user = %d", code)
	}
	if _, err := db.Pool.Exec(db.Ctx, `UPDATE users SET active = true WHERE id = $1`, owner.ID); err != nil {
		t.Fatal(err)
	}
	call(http.MethodDelete, fmt.Sprintf("/share-links/%v", open["id"]), nil, http.StatusNoContent)
	if code := visit(http.MethodGet, address, nil, nil).Code; code != http.StatusNotFound {
		t.Fatalf("deleted link = %d", code)
	}
	if _, err := db.Pool.Exec(db.Ctx, `UPDATE share_links SET expires_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if code := visit(http.MethodGet, lockedAddress, nil, pass).Code; code != http.StatusNotFound {
		t.Fatalf("expired link = %d", code)
	}
}
