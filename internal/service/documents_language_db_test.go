package service_test

import (
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

// Language inheritance on create: an explicit language wins
// (normalized), otherwise the parent page's language carries down,
// and root pages fall back to the site's default language.
func TestDocumentCreateInheritsParentLanguage(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	ctx := t.Context()

	parent, err := documents.Create(ctx, adminAccess(), userID, core.NewDocument{
		SiteID: siteID, Key: "parent-en", Type: core.DocumentTypePage, Language: "en",
	})
	if err != nil {
		t.Fatal(err)
	}
	child, err := documents.Create(ctx, adminAccess(), userID, core.NewDocument{
		SiteID: siteID, ParentID: &parent.ID, Key: "child", Type: core.DocumentTypePage,
	})
	if err != nil {
		t.Fatal(err)
	}
	if child.Language != "en" {
		t.Fatalf("child language = %q, want inherited en", child.Language)
	}

	root, err := documents.Create(ctx, adminAccess(), userID, core.NewDocument{
		SiteID: siteID, Key: "root-page", Type: core.DocumentTypePage,
	})
	if err != nil {
		t.Fatal(err)
	}
	if root.Language != "de" {
		t.Fatalf("root language = %q, want site default de", root.Language)
	}

	explicit, err := documents.Create(ctx, adminAccess(), userID, core.NewDocument{
		SiteID: siteID, ParentID: &parent.ID, Key: "child-fr", Type: core.DocumentTypePage, Language: "FR",
	})
	if err != nil {
		t.Fatal(err)
	}
	if explicit.Language != "fr" {
		t.Fatalf("explicit language = %q, want normalized fr", explicit.Language)
	}
}
