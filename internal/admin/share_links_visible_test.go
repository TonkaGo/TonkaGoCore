package admin_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// A time-limited link opens one saved page. Unsaved drafts and other
// unpublished documents stay hidden, although the creator sees them.
func TestShareLinkHidesOtherDrafts(t *testing.T) {
	handler, auth, db, state := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	call := func(method, path string, body any, want int) map[string]any {
		t.Helper()
		code, result := apiRequest(t, handler, cookies, method, "/admin/api/v1"+path, token, body)
		if code != want {
			t.Fatalf("%s %s = %d, want %d: %v", method, path, code, want, result)
		}
		return apiMap(t, result)
	}
	create := func(key, kind string) any {
		t.Helper()
		return call(http.MethodPost, "/documents", map[string]any{"site_id": 1, "parent_id": 1, "key": key, "type": kind, "language": "de"}, http.StatusCreated)["id"]
	}
	input := func(name, text string) map[string]any {
		return map[string]any{"name": name, "type": "core/input", "data": map[string]any{"text": text}}
	}
	page, snippet, secret, open := create("shared-page", "document"), create("teaser", "snippet"), create("secret-page", "document"), create("open-page", "document")
	call(http.MethodPost, fmt.Sprintf("/documents/%v/publish", open), map[string]any{"editables": []any{}}, http.StatusOK)
	call(http.MethodPost, fmt.Sprintf("/documents/%v/save", snippet), map[string]any{"editables": []any{input("headline", "saved teaser")}}, http.StatusOK)
	call(http.MethodPut, fmt.Sprintf("/documents/%v/draft", snippet), map[string]any{"editables": []any{input("headline", "unsaved teaser")}}, http.StatusOK)
	call(http.MethodPost, fmt.Sprintf("/documents/%v/save", page), map[string]any{"editables": []any{
		map[string]any{"name": "teaser", "type": "core/snippet", "data": map[string]any{"document_id": snippet}},
	}}, http.StatusOK)

	body := `{{ .Doc.Editable.Input "headline" }}{{ .Doc.Editable.Snippet "teaser" }}` +
		`{{ range .Doc.Tree.Documents.Children 1 }}[tree {{ .Key }}]{{ end }}{{ range .Doc.Document.Children 1 }}[child {{ .Key }}]{{ end }}` +
		`{{ with .Doc.Tree.Documents.ByID ` + fmt.Sprint(secret) + ` }}[id {{ .Key }}]{{ end }}` +
		`{{ with .Doc.Document.ByID ` + fmt.Sprint(secret) + ` }}[lookup {{ .Path }}]{{ end }}{{ with .Doc.Document.ByPath "/secret-page" }}[path {{ .Path }}]{{ end }}` +
		`{{ with .Doc.Document.ByID ` + fmt.Sprint(open) + ` }}[lookup {{ .Path }}]{{ end }}{{ if eq .Document.ID ` + fmt.Sprint(page) + ` }}{{ with .Doc.Property "teaser" }}[property {{ .Path }}]{{ end }}{{ end }}`
	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/layout.html":            &fstest.MapFile{Data: []byte(`{{ template "content" . }}`)},
		"site/documents/default.html": &fstest.MapFile{Data: []byte(`{{ define "content" }}` + body + `{{ end }}`)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	shared, err := strconv.ParseInt(fmt.Sprint(page), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	state.ElementExtras = service.NewElementExtrasService(store.NewElementExtras(db.Queries(), store.NewDocuments(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), store.NewObjects(db.Pool, db.Queries())), nil)
	if err := state.ElementExtras.SetProperty(db.Ctx, core.UserAccess{IsAdmin: true}, core.ElementKindDocument, shared, "/shared-page", core.ElementProperty{Key: "teaser", Type: "document", Data: fmt.Sprint(secret)}); err != nil {
		t.Fatal(err)
	}
	link := call(http.MethodPost, fmt.Sprintf("/documents/%v/share-links", page), map[string]any{"expires_at": time.Now().Add(time.Hour)}, http.StatusCreated)
	recorder := httptest.NewRecorder()
	admin.ShareRouter(state, render.NewThemeResolverFromEngine(templates)).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, link["path"].(string), nil))
	shown := recorder.Body.String()
	if recorder.Code != http.StatusOK {
		t.Fatalf("shared page = %d %s", recorder.Code, shown)
	}
	for _, want := range []string{"saved teaser", "[tree shared-page]", "[child shared-page]", "[tree open-page]", "[child open-page]", "[lookup ", "open-page]", "[property ]"} {
		if !strings.Contains(shown, want) {
			t.Errorf("%q is missing: %s", want, shown)
		}
	}
	for _, hidden := range []string{"unsaved teaser", "secret-page", "[tree teaser]", "[child teaser]"} {
		if strings.Contains(shown, hidden) {
			t.Errorf("%q is visible: %s", hidden, shown)
		}
	}
}
