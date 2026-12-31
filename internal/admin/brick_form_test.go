package admin_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/cache"
	"github.com/TonkaGo/TonkaGoCore/internal/editables"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
	"github.com/TonkaGo/TonkaGoCore/site"
	"github.com/TonkaGo/TonkaGoCore/site/form"
)

func TestBrickFormSubmit(t *testing.T) {
	_, auth, db, state := testState(t)
	state.Config.FormRateLimit = 50
	state.Config.FormRateWindow = 60
	dir := t.TempDir()
	folder := filepath.Join(dir, "signup")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "brick.json"), []byte(`{"key":"signup","fields":[{"name":"button","type":"input"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	markup := `<form id="{{ .BrickID }}">{{ .Form.Hidden }}[err:{{ .Form.Error "email" }}][val:{{ .Form.Value "email" }}][flash:{{ .Form.Flash }}]</form>`
	if err := os.WriteFile(filepath.Join(folder, "render.html"), []byte(markup), 0o644); err != nil {
		t.Fatal(err)
	}
	// A second type shows a form definition instead of own markup.
	folder = filepath.Join(dir, "rating")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "brick.json"), []byte(`{"key":"rating","fields":[{"name":"button","type":"input"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "render.html"), []byte(`{{ .Form.Render }}`), 0o644); err != nil {
		t.Fatal(err)
	}
	rating := form.New("rating").Text("note", form.Label("Note"), form.Required(), form.MaxLen(5)).MinDuration(0).Flash("Noted")
	ratingAction := func(ctx context.Context, _ string, _ map[string]any, _ bool, _ func(string, ...any) (string, error)) (map[string]any, error) {
		return nil, (&site.BrickContext{Context: ctx, Response: render.BrickResponse(ctx)}).Form(rating)
	}
	registry, err := editables.LoadAreaBricks(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	state.Bricks = registry
	var seenButton string
	var runsLock sync.Mutex
	runs := map[string]int{}
	var release chan struct{}
	state.BrickSubmits = map[string]site.BrickSubmit{"signup": func(c *site.BrickFormContext) error {
		seenButton = c.Setting("button")
		if c.Field("email") != "ok@example.test" {
			c.Fail("email", "Ungültige Adresse")
			return nil
		}
		message := c.Field("message")
		runsLock.Lock()
		runs[message]++
		runsLock.Unlock()
		switch message {
		case "slow":
			<-release
		case "broken":
			return errors.New("mail server down")
		}
		c.Flash("Danke " + c.Brick.ID)
		return nil
	}, "rating": func(c *site.BrickFormContext) error { return c.Handle(rating) }}
	templates, err := loadBrickFormTemplates()
	if err != nil {
		t.Fatal(err)
	}
	state.Cache = cache.NewMemory()
	state.Config.SSRCacheTTL = 60
	t.Cleanup(func() { _ = state.Cache.Close() })
	handler := http.NewServeMux()
	handler.Handle("/admin/", admin.Router(state, render.NewThemeResolverFromEngine(templates)))
	handler.Handle("/", web.Router(state, render.NewThemeResolverFromEngine(templates)))
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.test", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookie, token := loggedInAPISession(t, handler)
	code, body := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents", token,
		map[string]any{"site_id": 1, "parent_id": 1, "key": "brick-form", "type": "document"})
	if code != http.StatusCreated {
		t.Fatalf("document = %d, %v", code, body)
	}
	id := int(apiMap(t, body)["id"].(float64))
	code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents/"+itoa(id)+"/publish", token, map[string]any{
		"editables": []map[string]any{{"name": "areas:content", "type": "block", "data": map[string]any{
			"bricks": []map[string]any{
				{"id": "b1", "type": "signup", "data": map[string]any{"button": "Los"}},
				{"id": "b2", "type": "signup", "data": map[string]any{}},
				{"id": "b3", "type": "rating", "data": map[string]any{}},
				{"id": "b4", "type": "rating", "data": map[string]any{}},
			},
		}}},
	})
	if code != http.StatusOK {
		t.Fatalf("publish = %d, %v", code, body)
	}
	code, body = apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/sites/1", token,
		map[string]any{"root_document_id": id, "domains": []string{"bricks.example.test"}})
	if code != http.StatusOK {
		t.Fatalf("site = %d, %v", code, body)
	}

	// Render the same placements first with GET actions alone, then
	// submit handlers alone. Neither requires a page controller.
	submits := state.BrickSubmits
	state.BrickSubmits = nil
	calls := 0
	registry.SetActions(map[string]editables.BrickAction{"signup": func(context.Context, string, map[string]any, bool, func(string, ...any) (string, error)) (map[string]any, error) {
		calls++
		return nil, nil
	}})

	for i := 1; i <= 2; i++ {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://bricks.example.test/", nil))
		if rec.Code != 200 || calls != 2*i || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("brick render %d: status %d calls %d headers %v", i, rec.Code, calls, rec.Header())
		}
	}
	registry.SetActions(map[string]editables.BrickAction{"rating": ratingAction})
	state.BrickSubmits = submits
	get := httptest.NewRecorder()
	handler.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "http://bricks.example.test/", nil))
	matches := regexp.MustCompile(`name="_csrf" value="([^"]+)"`).FindStringSubmatch(get.Body.String())
	if get.Header().Get("Cache-Control") != "no-store" || get.Code != http.StatusOK || len(matches) != 2 || len(get.Result().Cookies()) != 1 ||
		!strings.Contains(get.Body.String(), `name="_brick" value="b1"`) || !strings.Contains(get.Body.String(), `name="_brick" value="b2"`) {
		t.Fatalf("GET = %d, %q", get.Code, get.Body.String())
	}
	formCookie := get.Result().Cookies()[0]
	post := func(values url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "http://bricks.example.test/", strings.NewReader(values.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for _, c := range cookies {
			request.AddCookie(c)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	if response := post(url.Values{"_csrf": {"wrong"}, "_brick": {"b1"}}, formCookie); response.Code != http.StatusForbidden {
		t.Fatalf("invalid CSRF = %d", response.Code)
	}
	for _, brick := range []string{"missing", "../x", ""} {
		if response := post(url.Values{"_csrf": {matches[1]}, "_brick": {brick}}, formCookie); response.Code != http.StatusBadRequest {
			t.Fatalf("brick %q = %d", brick, response.Code)
		}
	}
	invalid := post(url.Values{"_csrf": {matches[1]}, "_brick": {"b1"}, "email": {"<b>x</b>"}}, formCookie)
	html := invalid.Body.String()
	if invalid.Code != http.StatusUnprocessableEntity || seenButton != "Los" ||
		!strings.Contains(html, `<form id="b1">`) || strings.Count(html, "[err:Ungültige Adresse]") != 1 ||
		!strings.Contains(html, "[val:&lt;b&gt;x&lt;/b&gt;]") || strings.Count(html, "[err:]") != 1 {
		t.Fatalf("invalid = %d, %q", invalid.Code, html)
	}
	valid := post(url.Values{"_csrf": {matches[1]}, "_brick": {"b2"}, "email": {"ok@example.test"}}, formCookie)
	if valid.Code != http.StatusSeeOther {
		t.Fatalf("valid = %d, %q", valid.Code, valid.Body.String())
	}
	var flash *http.Cookie
	for _, c := range valid.Result().Cookies() {
		if strings.Contains(c.Name, "flash") {
			flash = c
		}
	}
	if flash == nil {
		t.Fatalf("no flash cookie: %v", valid.Result().Cookies())
	}
	follow := httptest.NewRecorder()
	followRequest := httptest.NewRequest(http.MethodGet, "http://bricks.example.test"+valid.Header().Get("Location"), nil)
	followRequest.AddCookie(formCookie)
	followRequest.AddCookie(flash)
	handler.ServeHTTP(follow, followRequest)
	if follow.Code != http.StatusOK || strings.Count(follow.Body.String(), "[flash:Danke b2]") != 1 ||
		strings.Count(follow.Body.String(), "[flash:]") != 1 || strings.Contains(follow.Body.String(), "page-flash:Danke") {
		t.Fatalf("flash = %d, %q", follow.Code, follow.Body.String())
	}

	// The same content from the same page runs once: reload, back button,
	// second click. Other content is a new submission.
	send := func(brick, message string) *httptest.ResponseRecorder {
		return post(url.Values{"_csrf": {matches[1]}, "_brick": {brick}, "email": {"ok@example.test"}, "message": {message}}, formCookie)
	}
	for range 3 {
		if response := send("b1", "hello"); response.Code != http.StatusSeeOther {
			t.Fatalf("repeated = %d, %q", response.Code, response.Body.String())
		}
	}
	send("b1", "hello again")
	send("b2", "hello")
	if runs["hello"] != 2 || runs["hello again"] != 1 {
		t.Fatalf("runs = %v, want one per brick and content", runs)
	}
	// An error may have happened after the email, so a reload never repeats it.
	if response := send("b1", "broken"); response.Code != http.StatusInternalServerError {
		t.Fatalf("broken = %d", response.Code)
	}
	if response := send("b1", "broken"); response.Code != http.StatusConflict || runs["broken"] != 1 {
		t.Fatalf("broken again = %d after %d runs", response.Code, runs["broken"])
	}
	// Two requests at once: the second waits for the result of the first.
	release = make(chan struct{})
	codes := make(chan int, 2)
	for range 2 {
		go func() { codes <- send("b1", "slow").Code }()
	}
	time.AfterFunc(500*time.Millisecond, func() { close(release) })
	if first, second := <-codes, <-codes; first != http.StatusSeeOther || second != http.StatusSeeOther || runs["slow"] != 1 {
		t.Fatalf("at once = %d and %d after %d runs", first, second, runs["slow"])
	}
	// Validation errors process nothing, the same form can be sent again.
	for range 2 {
		if again := post(url.Values{"_csrf": {matches[1]}, "_brick": {"b1"}, "email": {"wrong"}}, formCookie); again.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid again = %d", again.Code)
		}
	}

	// Two bricks with the same definition: unique ids, one stylesheet and
	// script, the honeypot, and errors only in the submitted brick.
	html = get.Body.String()
	for want, count := range map[string]int{
		`name="_brick" value="b3"`: 1, `name="_brick" value="b4"`: 1, `id="tf-b3-rating-note"`: 1, `for="tf-b4-rating-note"`: 1,
		"/_tonkago/forms.css": 1, "/_tonkago/forms.js": 1, "tonkago-form-hp": 2,
	} {
		if strings.Count(html, want) != count {
			t.Fatalf("%s: want %d in %q", want, count, html)
		}
	}
	invalid = post(url.Values{"_csrf": {matches[1]}, "_brick": {"b4"}, "_form": {"rating"}, "note": {"<too long>"}}, formCookie)
	html = invalid.Body.String()
	if invalid.Code != http.StatusUnprocessableEntity || strings.Count(html, "is-invalid") != 1 || strings.Count(html, "&lt;too long&gt;") != 1 ||
		strings.Index(html, "is-invalid") < strings.Index(html, `value="b4"`) {
		t.Fatalf("invalid definition form = %d, %q", invalid.Code, html)
	}
	if valid = post(url.Values{"_csrf": {matches[1]}, "_brick": {"b4"}, "_form": {"rating"}, "note": {"good"}}, formCookie); valid.Code != http.StatusSeeOther {
		t.Fatalf("definition form = %d, %q", valid.Code, valid.Body.String())
	}
	followRequest = httptest.NewRequest(http.MethodGet, "http://bricks.example.test/", nil)
	for _, c := range valid.Result().Cookies() {
		followRequest.AddCookie(c)
	}
	follow = httptest.NewRecorder()
	handler.ServeHTTP(follow, followRequest)
	if html = follow.Body.String(); strings.Count(html, "Noted") != 1 || strings.Index(html, "Noted") < strings.Index(html, `value="b4"`) {
		t.Fatalf("definition flash = %q", html)
	}
	// The Studio shows the form, but it cannot be sent.
	request := httptest.NewRequest(http.MethodGet, "/admin/api/v1/documents/"+itoa(id)+"/preview", nil)
	request.Header.Set("Cookie", cookie)
	preview := httptest.NewRecorder()
	handler.ServeHTTP(preview, request)
	if html = preview.Body.String(); preview.Code != http.StatusOK || !strings.Contains(html, `id="tf-b3-rating-note"`) || !strings.Contains(html, `class="tonkago-form-submit" disabled`) {
		t.Fatalf("preview = %d, %q", preview.Code, html)
	}
}

func loadBrickFormTemplates() (*render.TemplateEngine, error) {
	return render.LoadTemplateEngine(fstest.MapFS{
		"site/layout.html":            {Data: []byte(`{{template "content" .}}`)},
		"site/documents/default.html": {Data: []byte(`{{define "content"}}[page-flash:{{ .Form.Flash }}]{{ .Doc.Editable.Area "content" }}{{end}}`)},
	}, "")
}
