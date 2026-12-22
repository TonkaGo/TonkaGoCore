package service

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// TestListPredefinedForElement covers the editor-style defined
// property picker: definitions offered for the element kind (or all
// kinds when none are named) are listed for users with view right on
// the element, without requiring settings.manage.
func TestListPredefinedForElement(t *testing.T) {
	db := dbtest.New(t)
	var userID, pageID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO users (username,email,password_hash,display_name) VALUES ('prop-editor','prop@example.test','test','Editor') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id,key,path,type) VALUES (1,'prop-page','/prop-page','document') RETURNING id`).Scan(&pageID); err != nil {
		t.Fatal(err)
	}
	extras := NewElementExtrasService(store.NewElementExtras(db.Queries(), store.NewDocuments(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), store.NewObjects(db.Pool, db.Queries())), nil)
	admin := core.UserAccess{UserID: userID, IsAdmin: true}
	for _, definition := range []core.NewPredefinedProperty{
		{Name: "Für alle", Key: "everywhere", Type: "text", ElementTypes: nil},
		{Name: "Nur Dokumente", Key: "docs_only", Type: "bool", ElementTypes: []string{"document"}},
		{Name: "Nur Assets", Key: "assets_only", Type: "text", ElementTypes: []string{"asset"}},
	} {
		if _, err := extras.CreatePredefined(db.Ctx, admin, definition); err != nil {
			t.Fatalf("create predefined %s: %v", definition.Key, err)
		}
	}

	// Without settings.manage the admin list stays forbidden, but the
	// element picker works with plain view right on the document.
	editor := core.UserAccess{UserID: userID, Workspaces: []core.WorkspaceGrant{{
		RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/prop-page",
		Rights: core.PathRights{View: true},
	}}}
	if _, err := extras.ListPredefined(db.Ctx, editor); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("admin list without settings.manage = %v, want forbidden", err)
	}
	definitions, err := extras.ListPredefinedForElement(db.Ctx, editor, "document", "/prop-page")
	if err != nil {
		t.Fatalf("list for element: %v", err)
	}
	keys := make([]string, 0, len(definitions))
	for _, definition := range definitions {
		keys = append(keys, definition.Key)
	}
	if len(keys) != 2 || keys[0] != "docs_only" || keys[1] != "everywhere" {
		t.Fatalf("offered keys = %v, want [docs_only everywhere]", keys)
	}
	// No view right on the path: forbidden.
	outsider := core.UserAccess{UserID: userID}
	if _, err := extras.ListPredefinedForElement(db.Ctx, outsider, "document", "/prop-page"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("list without view right = %v, want forbidden", err)
	}
}

// TestSanitizePropertyKey covers the code-clean key normalization:
// umlauts transliterated, spaces/dashes collapsed, lowercase,
// leading digits prefixed — keys stay readable from templates.
func TestSanitizePropertyKey(t *testing.T) {
	cases := map[string]string{
		"Mein Schlüssel":      "mein_schluessel",
		"Größe ß":             "groesse_ss",
		"  --Hello--World-- ": "hello_world",
		"123 start":           "key_123_start",
		"café":                "cafe",
		"a.b_c d":             "a_b_c_d",
		"":                    "",
		"!!!":                 "",
		"ok_key1":             "ok_key1",
	}
	for raw, want := range cases {
		if got := sanitizePropertyKey(raw); got != want {
			t.Errorf("sanitizePropertyKey(%q) = %q, want %q", raw, got, want)
		}
	}
	if !validPropertyKey("mein_schluessel") || validPropertyKey("Mein Schlüssel") || validPropertyKey("1abc") {
		t.Fatal("validPropertyKey must accept only code-clean keys")
	}
}
