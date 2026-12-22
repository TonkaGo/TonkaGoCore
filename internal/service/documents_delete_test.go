package service_test

// Recursive subtree deletion for documents: a folder delete removes
// the whole subtree, refuses site start pages, and never touches
// referenced assets or objects.

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestDocumentDeleteRemovesWholeSubtree(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	ctx := t.Context()

	folder := mustDocument(t, documents, siteID, userID, nil, "ordner", core.DocumentTypeFolder)
	sub := mustDocument(t, documents, siteID, userID, &folder.ID, "unter", core.DocumentTypeFolder)
	page := mustDocument(t, documents, siteID, userID, &sub.ID, "seite", core.DocumentTypeDocument)
	siblingFolder := mustDocument(t, documents, siteID, userID, nil, "nebenan", core.DocumentTypeFolder)
	siblingPage := mustDocument(t, documents, siteID, userID, &siblingFolder.ID, "bleibt", core.DocumentTypeDocument)

	if err := documents.Delete(ctx, adminAccess(), folder.ID); err != nil {
		t.Fatalf("delete subtree: %v", err)
	}
	for _, deleted := range []int64{sub.ID, page.ID} {
		found, err := documents.Get(ctx, adminAccess(), deleted)
		if err != nil || found != nil {
			t.Fatalf("document %d after subtree delete = %v, %v", deleted, found, err)
		}
	}
	if found, err := documents.Get(ctx, adminAccess(), siblingPage.ID); err != nil || found == nil {
		t.Fatalf("sibling after subtree delete = %v, %v", found, err)
	}
}

func TestDocumentDeleteRefusesSiteRoot(t *testing.T) {
	documents, _, _ := newDocumentFixtures(t)
	ctx := t.Context()

	sites, err := documents.ListSites(ctx)
	if err != nil || len(sites) == 0 {
		t.Fatalf("list sites: %v", err)
	}
	var rootID int64
	for i := range sites {
		if sites[i].RootDocumentID != nil {
			rootID = *sites[i].RootDocumentID
			break
		}
	}
	if rootID == 0 {
		t.Skip("no site root configured in fixture")
	}
	if err := documents.Delete(ctx, adminAccess(), rootID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("delete site root = %v, want ErrConflict", err)
	}
}
