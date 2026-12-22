package service_test

// Recursive copy for documents: a folder copy duplicates the whole
// subtree (types, settings, draft editables, published state) under
// the target with suffixed keys on collision.

import (
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestDocumentCopyDuplicatesSubtree(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	ctx := t.Context()

	folder := mustDocument(t, documents, siteID, userID, nil, "quelle", core.DocumentTypeFolder)
	page := mustDocument(t, documents, siteID, userID, &folder.ID, "seite", core.DocumentTypeDocument)
	if _, err := documents.SaveEditables(ctx, adminAccess(), userID, page.ID, []core.DocumentEditable{
		{Name: "headline", Type: "input", Data: []byte(`{"text":"Hallo"}`)},
	}); err != nil {
		t.Fatalf("save editables: %v", err)
	}
	if _, err := documents.Publish(ctx, adminAccess(), userID, page.ID, []core.DocumentEditable{
		{Name: "headline", Type: "input", Data: []byte(`{"text":"Hallo"}`)},
	}); err != nil {
		t.Fatalf("publish page: %v", err)
	}
	target := mustDocument(t, documents, siteID, userID, nil, "ziel", core.DocumentTypeFolder)

	copied, err := documents.Copy(ctx, adminAccess(), userID, folder.ID, &target.ID)
	if err != nil {
		t.Fatalf("copy subtree: %v", err)
	}
	if copied.Path != "/ziel/quelle" {
		t.Fatalf("copy path = %q, want /ziel/quelle", copied.Path)
	}
	children, err := documents.ListChildren(ctx, adminAccess(), copied.ID)
	if err != nil || len(children) != 1 {
		t.Fatalf("copy children = %v, %v", children, err)
	}
	childCopy := children[0]
	if childCopy.Key != "seite" || !childCopy.Published {
		t.Fatalf("copied page = key %q published %v", childCopy.Key, childCopy.Published)
	}
	editables, err := documents.ListEditablesPublished(ctx, childCopy.ID)
	if err != nil || len(editables) != 1 || string(editables[0].Data) != `{"text": "Hallo"}` {
		t.Fatalf("copied live editables = %v, %v", editables, err)
	}

	// Second copy of the same source under the same target gets a
	// suffixed key instead of a unique violation.
	again, err := documents.Copy(ctx, adminAccess(), userID, folder.ID, &target.ID)
	if err != nil {
		t.Fatalf("second copy: %v", err)
	}
	if again.Key != "quelle-2" {
		t.Fatalf("second copy key = %q, want quelle-2", again.Key)
	}
	// The source is untouched.
	found, err := documents.Get(ctx, adminAccess(), page.ID)
	if err != nil || found == nil {
		t.Fatalf("source after copies = %v, %v", found, err)
	}
}

func TestDocumentCopyRefusesOwnSubtreeAndSiteRoot(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	ctx := t.Context()

	folder := mustDocument(t, documents, siteID, userID, nil, "ordner", core.DocumentTypeFolder)
	sub := mustDocument(t, documents, siteID, userID, &folder.ID, "unter", core.DocumentTypeFolder)
	if _, err := documents.Copy(ctx, adminAccess(), userID, folder.ID, &sub.ID); err == nil {
		t.Fatal("copy into own subtree must conflict")
	}

	sites, err := documents.ListSites(ctx)
	if err != nil || len(sites) == 0 {
		t.Fatalf("list sites: %v", err)
	}
	for i := range sites {
		if sites[i].RootDocumentID != nil {
			if _, err := documents.Copy(ctx, adminAccess(), userID, *sites[i].RootDocumentID, nil); err == nil {
				t.Fatal("copying the site root must conflict")
			}
			break
		}
	}
}
