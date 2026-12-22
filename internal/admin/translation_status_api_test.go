package admin_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func TestTranslationStatus(t *testing.T) {
	handler, auth, db, state := testState(t)
	owner, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	call := func(method, path string, body any, want int) map[string]any {
		t.Helper()
		code, result := apiRequest(t, handler, cookies, method, "/admin/api/v1"+path, token, body)
		if code != want {
			t.Fatalf("%s %s = %d, want %d: %v", method, path, code, want, result)
		}
		if result == nil {
			return nil
		}
		return apiMap(t, result)
	}
	create := func(key, language string) int {
		t.Helper()
		return int(call(http.MethodPost, "/documents", map[string]any{"site_id": 1, "parent_id": 1, "key": key, "type": "document", "language": language}, http.StatusCreated)["id"].(float64))
	}
	content := func(text string) map[string]any {
		return map[string]any{"editables": []map[string]any{{"name": "headline", "type": "input", "data": map[string]any{"text": text}}}}
	}
	publish := func(id int, text string) {
		t.Helper()
		call(http.MethodPost, fmt.Sprintf("/documents/%d/publish", id), content(text), http.StatusOK)
	}
	for _, code := range []string{"en", "fr"} {
		call(http.MethodPost, "/languages", map[string]any{"code": code, "name": code, "active": true}, http.StatusCreated)
	}
	about, aboutEN, single := create("ueber", "de"), create("about", "en"), create("preise", "de")
	create("only-en", "en") // no link, so no known source
	call(http.MethodPost, fmt.Sprintf("/documents/%d/translations/%d", about, aboutEN), nil, http.StatusOK)
	publish(about, "Über uns")

	// French is active, but no page of the website uses it.
	states := func(query string) string {
		t.Helper()
		list := []string{}
		for _, entry := range call(http.MethodGet, "/translation-status"+query, nil, http.StatusOK)["rows"].([]any) {
			row := entry.(map[string]any)
			if path := row["source_path"].(string); strings.HasSuffix(path, "/ueber") || strings.HasSuffix(path, "/preise") || strings.HasSuffix(path, "/only-en") {
				list = append(list, fmt.Sprint(path[strings.LastIndex(path, "/")+1:], " ", row["language"], " ", row["status"], " ", row["document_id"]))
			}
		}
		return strings.Join(list, ", ")
	}
	expect := func(query, want string) {
		t.Helper()
		if got := states(query); got != want {
			t.Errorf("status%s = %q, want %q", query, got, want)
		}
	}
	expect("", fmt.Sprintf("preise en missing 0, ueber en unchecked %d", aboutEN))
	expect("?status=missing", "preise en missing 0")
	expect("?language=fr", "")
	expect(fmt.Sprintf("?document_id=%d", single), "preise en missing 0")
	call(http.MethodGet, "/translation-status?status=nope", nil, http.StatusBadRequest)
	call(http.MethodGet, "/translation-status?document_id=x", nil, http.StatusBadRequest)

	hash := func() string {
		t.Helper()
		row := call(http.MethodGet, fmt.Sprintf("/translation-status?document_id=%d&status=%s", aboutEN, "unchecked"), nil, http.StatusOK)["rows"].([]any)
		if len(row) == 0 {
			row = call(http.MethodGet, fmt.Sprintf("/translation-status?document_id=%d&status=outdated", aboutEN), nil, http.StatusOK)["rows"].([]any)
		}
		return row[0].(map[string]any)["source_hash"].(string)
	}
	seen, check := hash(), fmt.Sprintf("/documents/%d/translation-check", aboutEN)
	call(http.MethodPost, check, map[string]any{"source_hash": seen}, http.StatusOK)
	expect("", "preise en missing 0")
	expect("?status=current", fmt.Sprintf("ueber en current %d", aboutEN))

	// A saved draft is not public yet. The same content is no change.
	call(http.MethodPost, fmt.Sprintf("/documents/%d/save", about), content("Entwurf"), http.StatusOK)
	expect("?status=outdated", "")
	publish(about, "Über uns")
	expect("?status=outdated", "")
	publish(about, "Über unser Team")
	expect("?status=outdated", fmt.Sprintf("ueber en outdated %d", aboutEN))
	// The user has seen an older source.
	call(http.MethodPost, check, map[string]any{"source_hash": seen}, http.StatusConflict)
	call(http.MethodPost, check, map[string]any{"source_hash": hash()}, http.StatusOK)
	expect("?status=current", fmt.Sprintf("ueber en current %d", aboutEN))
	call(http.MethodPost, fmt.Sprintf("/documents/%d/translation-check", about), map[string]any{"source_hash": seen}, http.StatusNotFound)

	if code, _ := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1"+check, "", map[string]any{"source_hash": seen}); code != http.StatusForbidden {
		t.Errorf("without CSRF token = %d", code)
	}
	if code, _ := apiRequest(t, handler, "", http.MethodGet, "/admin/api/v1/translation-status", "", nil); code != http.StatusUnauthorized {
		t.Errorf("without login = %d", code)
	}

	// Rights: a hidden translation is neither missing nor listed.
	view := core.PathRights{List: true, View: true}
	editor := core.UserAccess{UserID: owner.ID, Workspaces: []core.WorkspaceGrant{{RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/", Rights: view}}}
	english, err := state.Documents.Get(db.Ctx, core.UserAccess{IsAdmin: true}, int64(aboutEN))
	if err != nil {
		t.Fatal(err)
	}
	count := func(access core.UserAccess) int {
		t.Helper()
		overview, err := state.TranslationStatus.Overview(db.Ctx, access, service.TranslationFilter{Status: "current", DocumentID: int64(about)})
		if err != nil {
			t.Fatal(err)
		}
		return len(overview.Rows) + overview.Counts["missing"]
	}
	if got := count(editor); got != 1 {
		t.Errorf("viewer sees %d", got)
	}
	if err := state.TranslationStatus.Confirm(db.Ctx, editor, int64(aboutEN), seen); err == nil {
		t.Error("a viewer can confirm")
	}
	editor.Workspaces = append(editor.Workspaces, core.WorkspaceGrant{RoleID: 1, ElementType: core.ElementDocument, PathPrefix: english.Path})
	if got := count(editor); got != 0 {
		t.Errorf("hidden translation is counted: %d", got)
	}

	// Version contents for the comparison.
	versions := call(http.MethodGet, fmt.Sprintf("/documents/%d/versions/1", about), nil, http.StatusOK)
	if got := fmt.Sprint(versions["editables"]); !strings.Contains(got, "Über uns") || !strings.Contains(got, "headline") {
		t.Errorf("version = %s", got)
	}
	call(http.MethodGet, fmt.Sprintf("/documents/%d/versions/99", about), nil, http.StatusNotFound)
}
