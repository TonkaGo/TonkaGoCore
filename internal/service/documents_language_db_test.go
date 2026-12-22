package service_test

import (
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// Language inheritance on create: an explicit language wins
// (normalized), otherwise the parent page's language carries down,
// and root pages fall back to the site's default language.
func TestDocumentCreateInheritsParentLanguage(t *testing.T) {
	db := dbtest.New(t)
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "Korrekt-Pferd-42-Batterie!", "Editor", false)
	if err != nil {
		t.Fatal(err)
	}
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	sites, err := documents.ListSites(db.Ctx)
	if err != nil || len(sites) == 0 {
		t.Fatalf("list sites: %v", err)
	}
	siteID := sites[0].ID
	if _, err := db.Pool.Exec(db.Ctx, "INSERT INTO languages (code, name, is_default, active) VALUES ('en', 'English', false, true), ('fr', 'Français', false, true) ON CONFLICT (code) DO NOTHING"); err != nil {
		t.Fatalf("seed languages: %v", err)
	}
	ctx := t.Context()

	parent, err := documents.Create(ctx, adminAccess(), user.ID, core.NewDocument{
		SiteID: siteID, Key: "parent-en", Type: core.DocumentTypeDocument, Language: "en",
	})
	if err != nil {
		t.Fatal(err)
	}
	child, err := documents.Create(ctx, adminAccess(), user.ID, core.NewDocument{
		SiteID: siteID, ParentID: &parent.ID, Key: "child", Type: core.DocumentTypeDocument,
	})
	if err != nil {
		t.Fatal(err)
	}
	if child.Language != "en" {
		t.Fatalf("child language = %q, want inherited en", child.Language)
	}

	root, err := documents.Create(ctx, adminAccess(), user.ID, core.NewDocument{
		SiteID: siteID, Key: "root-page", Type: core.DocumentTypeDocument,
	})
	if err != nil {
		t.Fatal(err)
	}
	if root.Language != "de" {
		t.Fatalf("root language = %q, want site default de", root.Language)
	}

	explicit, err := documents.Create(ctx, adminAccess(), user.ID, core.NewDocument{
		SiteID: siteID, ParentID: &parent.ID, Key: "child-fr", Type: core.DocumentTypeDocument, Language: "FR",
	})
	if err != nil {
		t.Fatal(err)
	}
	if explicit.Language != "fr" {
		t.Fatalf("explicit language = %q, want normalized fr", explicit.Language)
	}
}
