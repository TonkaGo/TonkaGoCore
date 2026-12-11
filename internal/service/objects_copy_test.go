package service_test

// Recursive copy for objects: a folder copy duplicates the subtree
// with working-state data and published state, suffixed keys on
// collision; inheriting sources are refused.

import (
	"testing"
)

func TestObjectCopyDuplicatesSubtree(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "NewsArticle", newsClassDefinition)

	folder, err := f.objects.CreateFolder(ctx, adminAccess(), f.userID, nil, "ordner", 0)
	if err != nil {
		t.Fatalf("create folder: %v", err)
	}
	child, err := f.objects.CreateObject(ctx, adminAccess(), f.userID, &folder.ID, "kind", "NewsArticle",
		jsonMap(t, `{"title": {"de": "Hallo"}, "date": "2026-12-03"}`), 0)
	if err != nil {
		t.Fatalf("create child: %v", err)
	}
	if _, err := f.objects.Publish(ctx, adminAccess(), f.userID, child.ID, 1); err != nil {
		t.Fatalf("publish child: %v", err)
	}
	target, err := f.objects.CreateFolder(ctx, adminAccess(), f.userID, nil, "ziel", 0)
	if err != nil {
		t.Fatalf("create target: %v", err)
	}

	copied, err := f.objects.Copy(ctx, adminAccess(), f.userID, folder.ID, &target.ID)
	if err != nil {
		t.Fatalf("copy subtree: %v", err)
	}
	if copied.Path != "/ziel/ordner" {
		t.Fatalf("copy path = %q, want /ziel/ordner", copied.Path)
	}
	children, err := f.objects.Get(ctx, adminAccess(), copied.ID)
	if err != nil || children == nil {
		t.Fatalf("get copy root = %v, %v", children, err)
	}
	kids, err := f.objects.ListChildren(ctx, adminAccess(), copied.ID)
	if err != nil || len(kids) != 1 {
		t.Fatalf("copy children = %v, %v", kids, err)
	}
	childCopy := kids[0]
	if childCopy.Key != "kind" || !childCopy.Published {
		t.Fatalf("copied child = key %q published %v", childCopy.Key, childCopy.Published)
	}
	state, err := f.objects.Get(ctx, adminAccess(), childCopy.ID)
	if err != nil || state == nil {
		t.Fatalf("get copied child = %v, %v", state, err)
	}
	if string(state.Data) == "" {
		t.Fatal("copied child carries no data")
	}

	// Second copy under the same target gets a suffixed key.
	again, err := f.objects.Copy(ctx, adminAccess(), f.userID, folder.ID, &target.ID)
	if err != nil {
		t.Fatalf("second copy: %v", err)
	}
	if again.Key != "ordner-2" {
		t.Fatalf("second copy key = %q, want ordner-2", again.Key)
	}
	// Copying into the own subtree is refused; the source survives.
	if _, err := f.objects.Copy(ctx, adminAccess(), f.userID, folder.ID, &folder.ID); err == nil {
		t.Fatal("copy into own subtree must conflict")
	}
	found, err := f.objects.Get(ctx, adminAccess(), child.ID)
	if err != nil || found == nil {
		t.Fatalf("source after copies = %v, %v", found, err)
	}
}
