package service_test

// Link documents (editor-style), the recursive navigation and the
// publish flow of link/folder documents (ARCHITECTURE.md §5.3, §12).

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func newDocumentFixtures(t *testing.T) (*service.DocumentService, int64, int64) {
	t.Helper()
	db := dbtest.New(t)
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "Korrekt-Pferd-42-Batterie!", "Editor", false)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	sites, err := documents.ListSites(db.Ctx)
	if err != nil || len(sites) == 0 {
		t.Fatalf("list sites: %v", err)
	}
	return documents, sites[0].ID, user.ID
}

func mustDocument(t *testing.T, documents *service.DocumentService, siteID, userID int64, parentID *int64, key, documentType string) core.Document {
	t.Helper()
	document, err := documents.Create(t.Context(), adminAccess(), userID, core.NewDocument{
		SiteID:   siteID,
		ParentID: parentID,
		Key:      key,
		Type:     documentType,
		Language: "de",
	})
	if err != nil {
		t.Fatalf("create document %s: %v", key, err)
	}
	return document
}

func TestUpdateSettingsValidatesLinkTargets(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	link := mustDocument(t, documents, siteID, userID, nil, "extern", core.DocumentTypeLink)

	cases := []struct {
		name     string
		settings core.Document
		wantErr  error
	}{
		{"missing target", core.Document{NavName: "Extern"}, core.ErrInvalid},
		{"url", core.Document{LinkTarget: "https://example.com/page"}, nil},
		{"mailto", core.Document{LinkTarget: "mailto:hi@example.com"}, nil},
		{"bad scheme", core.Document{LinkTarget: "ftp://example.com"}, core.ErrInvalid},
		{"relative path", core.Document{LinkTarget: "/other-page"}, core.ErrInvalid},
		{"empty mailto", core.Document{LinkTarget: "mailto:"}, core.ErrInvalid},
		{"two targets", core.Document{LinkTarget: "https://example.com", LinkDocumentID: ptrInt64(5)}, core.ErrInvalid},
	}
	for _, testCase := range cases {
		_, err := documents.UpdateSettings(t.Context(), adminAccess(), link.ID, testCase.settings)
		if testCase.wantErr == nil && err != nil {
			t.Fatalf("%s: %v, want ok", testCase.name, err)
		}
		if testCase.wantErr != nil && !errors.Is(err, testCase.wantErr) {
			t.Fatalf("%s: %v, want %v", testCase.name, err, testCase.wantErr)
		}
	}
}

// A page must not carry link targets: link_asset_id on a non-link
// document would make the asset public without the target check.
func TestUpdateSettingsDropsLinkTargetsOnPages(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	page := mustDocument(t, documents, siteID, userID, nil, "seite", core.DocumentTypeDocument)
	updated, err := documents.UpdateSettings(t.Context(), adminAccess(), page.ID, core.Document{
		NavName:        "Seite",
		LinkTarget:     "https://example.com",
		LinkDocumentID: ptrInt64(5),
		LinkAssetID:    ptrInt64(7),
	})
	if err != nil {
		t.Fatalf("update settings: %v", err)
	}
	if updated.LinkAssetID != nil || updated.LinkDocumentID != nil || updated.LinkTarget != "" {
		t.Fatalf("link targets stored on a page: %+v", updated)
	}
}

// A rename re-paths the whole subtree: path-based rights and later
// subtree rewrites must see the current paths.
func TestRenameRewritesDescendantPaths(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	ctx := t.Context()
	parent := mustDocument(t, documents, siteID, userID, nil, "eltern", core.DocumentTypeDocument)
	child := mustDocument(t, documents, siteID, userID, &parent.ID, "kind", core.DocumentTypeDocument)
	grandchild := mustDocument(t, documents, siteID, userID, &child.ID, "enkel", core.DocumentTypeDocument)
	if _, err := documents.Rename(ctx, adminAccess(), parent.ID, "neu"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	loaded, err := documents.Get(ctx, adminAccess(), grandchild.ID)
	if err != nil || loaded == nil {
		t.Fatalf("load grandchild: %v", err)
	}
	if want := strings.Replace(grandchild.Path, "/eltern/", "/neu/", 1); loaded.Path != want {
		t.Fatalf("grandchild path = %q, want %q", loaded.Path, want)
	}
}

func TestLinkTargetOfFollowsRenames(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	ctx := t.Context()

	target := mustDocument(t, documents, siteID, userID, nil, "ziel", core.DocumentTypeDocument)
	if _, err := documents.Publish(ctx, adminAccess(), userID, target.ID, nil); err != nil {
		t.Fatalf("publish target: %v", err)
	}
	link := mustDocument(t, documents, siteID, userID, nil, "verweis", core.DocumentTypeLink)
	if _, err := documents.UpdateSettings(ctx, adminAccess(), link.ID, core.Document{LinkDocumentID: &target.ID}); err != nil {
		t.Fatalf("set link document: %v", err)
	}

	loaded, err := documents.Get(ctx, adminAccess(), link.ID)
	if err != nil || loaded == nil {
		t.Fatalf("load link: %v", err)
	}
	if got := documents.LinkTargetOf(ctx, loaded); got != "/ziel" {
		t.Fatalf("link target = %q, want /ziel", got)
	}

	// The reference is by ID: a rename of the target document moves the
	// resolved URL with it.
	if _, err := documents.Rename(ctx, adminAccess(), target.ID, "neues-ziel"); err != nil {
		t.Fatalf("rename target: %v", err)
	}
	loaded, _ = documents.Get(ctx, adminAccess(), link.ID)
	if got := documents.LinkTargetOf(ctx, loaded); got != "/neues-ziel" {
		t.Fatalf("link target after rename = %q, want /neues-ziel", got)
	}
}

func TestLinkTargetOfResolvesAssetAndExternal(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	assetID := int64(7)

	assetLink := mustDocument(t, documents, siteID, userID, nil, "datei", core.DocumentTypeLink)
	if got := documents.LinkTargetOf(t.Context(), &core.Document{ID: assetLink.ID, LinkAssetID: &assetID}); got != "/asset/7" {
		t.Fatalf("asset link = %q, want /asset/7", got)
	}

	external := mustDocument(t, documents, siteID, userID, nil, "web", core.DocumentTypeLink)
	if got := documents.LinkTargetOf(t.Context(), &core.Document{ID: external.ID, LinkTarget: "https://example.org"}); got != "https://example.org" {
		t.Fatalf("external link = %q, want https://example.org", got)
	}
}

func TestSiteLinkTargetUsesMostSpecificHomeAndHandlesCycles(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	ctx := t.Context()
	root := mustDocument(t, documents, siteID, userID, nil, "main", core.DocumentTypeDocument)
	nested := mustDocument(t, documents, siteID, userID, &root.ID, "other", core.DocumentTypeDocument)
	target := mustDocument(t, documents, siteID, userID, &nested.ID, "target", core.DocumentTypeDocument)
	for _, id := range []int64{root.ID, nested.ID, target.ID} {
		if _, err := documents.Publish(ctx, adminAccess(), userID, id, nil); err != nil {
			t.Fatal(err)
		}
	}
	current, err := documents.UpdateSiteRoot(ctx, adminAccess(), siteID, &root.ID, []string{"main.example"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	other, err := documents.CreateSite(ctx, adminAccess(), nested.ID, service.SiteUpdate{})
	if err != nil {
		t.Fatal(err)
	}
	link := &core.Document{LinkDocumentID: &target.ID}
	if got, err := documents.LinkTargetForSite(ctx, link, &current); err != nil || got != "/target" {
		t.Fatalf("site without domain = %q, %v", got, err)
	}
	domains := []string{"other.example"}
	if _, err := documents.UpdateSite(ctx, adminAccess(), other.ID, service.SiteUpdate{Domains: &domains}); err != nil {
		t.Fatal(err)
	}
	if got, err := documents.LinkTargetForSite(ctx, link, &current); err != nil || got != "https://other.example/target" {
		t.Fatalf("nested site target = %q, %v", got, err)
	}
	if got, err := documents.LinkTargetForSite(ctx, link, &other); err != nil || got != "/target" {
		t.Fatalf("same site target = %q, %v", got, err)
	}
	cycle := mustDocument(t, documents, siteID, userID, &root.ID, "cycle", core.DocumentTypeLink)
	if _, err := documents.UpdateSettings(ctx, adminAccess(), cycle.ID, core.Document{LinkDocumentID: &cycle.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := documents.Publish(ctx, adminAccess(), userID, cycle.ID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := documents.LinkTargetForSite(ctx, &core.Document{LinkDocumentID: &cycle.ID}, &current); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("cyclic target = %v, want invalid", err)
	}
}

func TestNavigationIncludesSubpagesFoldersAndLinks(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	ctx := t.Context()

	root := mustDocument(t, documents, siteID, userID, nil, "start", core.DocumentTypeDocument)
	// Make the root the site's Startseite so the navigation starts
	// below it (editor-style multi-site).
	if _, err := documents.UpdateSiteRoot(ctx, adminAccess(), siteID, &root.ID, []string{}, nil); err != nil {
		t.Fatalf("set site root: %v", err)
	}

	about := mustDocument(t, documents, siteID, userID, &root.ID, "ueber-uns", core.DocumentTypeDocument)
	team := mustDocument(t, documents, siteID, userID, &about.ID, "team", core.DocumentTypeDocument)
	external := mustDocument(t, documents, siteID, userID, &root.ID, "extern", core.DocumentTypeLink)
	if _, err := documents.UpdateSettings(ctx, adminAccess(), external.ID, core.Document{LinkTarget: "https://example.org", NavName: "Extern"}); err != nil {
		t.Fatalf("set link target: %v", err)
	}
	group := mustDocument(t, documents, siteID, userID, &root.ID, "gruppe", core.DocumentTypeFolder)
	groupChild := mustDocument(t, documents, siteID, userID, &group.ID, "gruppendetail", core.DocumentTypeDocument)
	hidden := mustDocument(t, documents, siteID, userID, &root.ID, "versteckt", core.DocumentTypeDocument)
	if _, err := documents.UpdateSettings(ctx, adminAccess(), hidden.ID, core.Document{NavHidden: true}); err != nil {
		t.Fatalf("hide page: %v", err)
	}

	// Publish everything the navigation should show.
	// The folder needs none.
	for _, id := range []int64{root.ID, about.ID, team.ID, external.ID, groupChild.ID} {
		if _, err := documents.Publish(ctx, adminAccess(), 1, id, nil); err != nil {
			t.Fatalf("publish %d: %v", id, err)
		}
	}

	loaded, err := documents.Get(ctx, adminAccess(), team.ID)
	if err != nil || loaded == nil {
		t.Fatalf("load team: %v", err)
	}
	entries := documents.Navigation(ctx, loaded)

	if len(entries) != 3 {
		t.Fatalf("entries = %d, want 3 (%+v)", len(entries), entries)
	}

	var aboutEntry *core.NavEntry
	for i := range entries {
		if entries[i].Label != "" && entries[i].URL == "/start/ueber-uns" {
			aboutEntry = &entries[i]
		}
	}
	if aboutEntry == nil {
		t.Fatalf("about entry missing: %+v", entries)
	}
	if !aboutEntry.Active {
		t.Fatalf("ancestor of /start/ueber-uns/team should be active")
	}
	if len(aboutEntry.Children) != 1 || aboutEntry.Children[0].URL != "/start/ueber-uns/team" || !aboutEntry.Children[0].Active {
		t.Fatalf("about children = %+v, want active /start/ueber-uns/team", aboutEntry.Children)
	}

	// External links resolve their stored target.
	var linkSeen bool
	for _, entry := range entries {
		if entry.URL == "https://example.org" {
			linkSeen = true
			if entry.Active {
				t.Fatalf("external link must not be active")
			}
		}
	}
	if !linkSeen {
		t.Fatalf("external link entry missing: %+v", entries)
	}

	// Folders group their children and lead to the first one.
	var groupSeen bool
	for _, entry := range entries {
		if entry.URL == "/start/gruppe/gruppendetail" && !entry.Active && entry.Label != "" && len(entry.Children) == 1 && entry.Children[0].URL == "/start/gruppe/gruppendetail" {
			groupSeen = true
		}
	}
	if !groupSeen {
		t.Fatalf("folder group entry missing: %+v", entries)
	}
	inside, err := documents.Get(ctx, adminAccess(), groupChild.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range documents.Navigation(ctx, inside) {
		if entry.Active != (entry.URL == "/start/gruppe/gruppendetail") {
			t.Errorf("only the folder of the open page is active: %+v", entry)
		}
	}
	if target, err := documents.FolderTargetForSite(ctx, &group, nil); err != nil || target != "/start/gruppe/gruppendetail" {
		t.Errorf("folder target = %q, %v", target, err)
	}
	if _, err := documents.UpdateSettings(ctx, adminAccess(), group.ID, core.Document{NavHidden: true}); err != nil {
		t.Fatal(err)
	}
	if entries := documents.Navigation(ctx, loaded); len(entries) != 2 {
		t.Errorf("hidden folder still in the menu: %+v", entries)
	}
}

// TestSlashRootNavigation: a site root stored at path "/" (Editor-
// style home at the URL root) produces children at "/key" and
// navigation URLs without a prefix, active marking keeps working.
func TestSlashRootNavigation(t *testing.T) {
	db := dbtest.New(t)
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "Korrekt-Pferd-42-Batterie!", "Editor", false)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	sites, err := documents.ListSites(db.Ctx)
	if err != nil || len(sites) == 0 {
		t.Fatalf("list sites: %v", err)
	}
	siteID := sites[0].ID
	// The consolidated seed already creates the "/" homepage; this
	// test simulates a legacy install whose root still lives at
	// "/start", so clear the seeded root first (throwaway test DB).
	if _, err := db.Pool.Exec(db.Ctx, `DELETE FROM documents WHERE path = '/' AND site_id = $1`, siteID); err != nil {
		t.Fatalf("clear seeded slash root: %v", err)
	}
	root := mustDocument(t, documents, siteID, user.ID, nil, "start", core.DocumentTypeDocument)
	if _, err := documents.UpdateSiteRoot(db.Ctx, adminAccess(), siteID, &root.ID, []string{}, nil); err != nil {
		t.Fatalf("set site root: %v", err)
	}
	about := mustDocument(t, documents, siteID, user.ID, &root.ID, "ueber-uns", core.DocumentTypeDocument)

	// Rewrite the subtree to the slash root, as the data conversion
	// does for existing installs.
	if _, err := db.Pool.Exec(db.Ctx,
		`UPDATE documents SET path = CASE WHEN path = '/start' THEN '/' ELSE substr(path, length('/start') + 1) END
		 WHERE id = $1 OR path LIKE '/start/%'`, root.ID); err != nil {
		t.Fatalf("rewrite to slash root: %v", err)
	}
	loadedRoot, err := documents.Get(db.Ctx, adminAccess(), root.ID)
	if err != nil || loadedRoot == nil || loadedRoot.Path != "/" {
		t.Fatalf("root after rewrite: %+v err=%v", loadedRoot, err)
	}
	loadedAbout, err := documents.Get(db.Ctx, adminAccess(), about.ID)
	if err != nil || loadedAbout == nil || loadedAbout.Path != "/ueber-uns" {
		t.Fatalf("about after rewrite: %+v err=%v", loadedAbout, err)
	}

	// New children of the slash root join without a double slash.
	team := mustDocument(t, documents, siteID, user.ID, &about.ID, "team", core.DocumentTypeDocument)
	if team.Path != "/ueber-uns/team" {
		t.Fatalf("grandchild path = %q, want /ueber-uns/team", team.Path)
	}
	contact := mustDocument(t, documents, siteID, user.ID, &root.ID, "kontakt", core.DocumentTypeDocument)
	if contact.Path != "/kontakt" {
		t.Fatalf("child of slash root = %q, want /kontakt", contact.Path)
	}

	for _, id := range []int64{root.ID, about.ID, team.ID, contact.ID} {
		if _, err := documents.Publish(db.Ctx, adminAccess(), user.ID, id, nil); err != nil {
			t.Fatalf("publish %d: %v", id, err)
		}
	}
	loadedTeam, err := documents.Get(db.Ctx, adminAccess(), team.ID)
	if err != nil || loadedTeam == nil {
		t.Fatalf("load team: %v", err)
	}
	entries, err := documents.NavigationForSite(db.Ctx, loadedTeam, &core.Site{RootDocumentID: &root.ID})
	if err != nil {
		t.Fatalf("navigation for site: %v", err)
	}
	var aboutEntry, contactEntry *core.NavEntry
	for i := range entries {
		switch entries[i].URL {
		case "/ueber-uns":
			aboutEntry = &entries[i]
		case "/kontakt":
			contactEntry = &entries[i]
		}
	}
	if aboutEntry == nil || contactEntry == nil {
		t.Fatalf("entries = %+v, want /ueber-uns and /kontakt", entries)
	}
	if !aboutEntry.Active {
		t.Fatalf("ancestor of /ueber-uns/team should be active")
	}
	if len(aboutEntry.Children) != 1 || aboutEntry.Children[0].URL != "/ueber-uns/team" || !aboutEntry.Children[0].Active {
		t.Fatalf("about children = %+v, want active /ueber-uns/team", aboutEntry.Children)
	}
	if contactEntry.Active {
		t.Fatalf("/kontakt must not be active on /ueber-uns/team")
	}

	// Renaming the slash root keeps its path at "/".
	renamed, err := documents.Rename(db.Ctx, adminAccess(), root.ID, "home")
	if err != nil {
		t.Fatalf("rename slash root: %v", err)
	}
	if renamed.Path != "/" {
		t.Fatalf("renamed slash root path = %q, want /", renamed.Path)
	}
	// Moving the slash root is refused.
	if _, err := documents.MoveDocument(db.Ctx, adminAccess(), root.ID, nil); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("move slash root = %v, want ErrConflict", err)
	}
	// It always stays locked, also when its subtree is unlocked.
	if _, err := documents.SetLocked(db.Ctx, adminAccess(), root.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := documents.SetLocked(db.Ctx, adminAccess(), root.ID, false); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("unlock slash root = %v, want ErrConflict", err)
	}
	if _, err := documents.SetLockedSubtree(db.Ctx, adminAccess(), root.ID, false); err != nil {
		t.Fatal(err)
	}
	if locked, err := documents.Get(db.Ctx, adminAccess(), root.ID); err != nil || !locked.Locked {
		t.Fatalf("slash root after unlocking the subtree = %+v, %v", locked, err)
	}
	// It cannot be deleted, whether a website uses it or not.
	if err := documents.Delete(db.Ctx, adminAccess(), root.ID); !errors.Is(err, core.ErrConflict) || !strings.Contains(err.Error(), "top-level") {
		t.Fatalf("delete slash root = %v, want the protected top page", err)
	}
	// Pages without a parent go below it, never next to it.
	beside := mustDocument(t, documents, root.SiteID, 0, nil, "beside", core.DocumentTypeDocument)
	if beside.ParentID == nil || *beside.ParentID != root.ID {
		t.Fatalf("created parent = %v, want %d", beside.ParentID, root.ID)
	}
	moved, err := documents.MoveDocument(db.Ctx, adminAccess(), mustDocument(t, documents, root.SiteID, 0, &beside.ID, "inner", core.DocumentTypeDocument).ID, nil)
	if err != nil || moved.Path != "/inner" || moved.ParentID == nil || *moved.ParentID != root.ID {
		t.Fatalf("moved to the top = %+v, %v", moved, err)
	}
}

func TestPublishLinkAndFolderDocuments(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	ctx := t.Context()

	link := mustDocument(t, documents, siteID, userID, nil, "extern", core.DocumentTypeLink)
	// Publish without a target must fail.
	if _, err := documents.Publish(ctx, adminAccess(), userID, link.ID, nil); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("publish link without target = %v, want ErrInvalid", err)
	}
	if _, err := documents.UpdateSettings(ctx, adminAccess(), link.ID, core.Document{LinkTarget: "https://example.org"}); err != nil {
		t.Fatalf("set target: %v", err)
	}
	version, err := documents.Publish(ctx, adminAccess(), userID, link.ID, nil)
	if err != nil {
		t.Fatalf("publish link: %v", err)
	}
	if version != 1 {
		t.Fatalf("version = %d, want 1", version)
	}
	published, _ := documents.Get(ctx, adminAccess(), link.ID)
	if published == nil || !published.Published {
		t.Fatalf("link not published")
	}

	folder := mustDocument(t, documents, siteID, userID, nil, "gruppe", core.DocumentTypeFolder)
	if _, err := documents.Publish(ctx, adminAccess(), userID, folder.ID, nil); err != nil {
		t.Fatalf("publish folder: %v", err)
	}
}

func TestReorderSortsChildren(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	ctx := t.Context()

	parent := mustDocument(t, documents, siteID, userID, nil, "start", core.DocumentTypeDocument)
	alpha := mustDocument(t, documents, siteID, userID, &parent.ID, "alpha", core.DocumentTypeDocument)
	beta := mustDocument(t, documents, siteID, userID, &parent.ID, "beta", core.DocumentTypeDocument)
	gamma := mustDocument(t, documents, siteID, userID, &parent.ID, "gamma", core.DocumentTypeDocument)

	// gamma, alpha, beta in one call.
	if err := documents.Reorder(ctx, adminAccess(), &parent.ID, []int64{gamma.ID, alpha.ID, beta.ID}); err != nil {
		t.Fatalf("reorder: %v", err)
	}
	children, err := documents.ListChildren(ctx, adminAccess(), parent.ID)
	if err != nil {
		t.Fatalf("list children: %v", err)
	}
	var keys []string
	for _, child := range children {
		keys = append(keys, child.Key)
	}
	if keys[0] != "gamma" || keys[1] != "alpha" || keys[2] != "beta" {
		t.Fatalf("order = %v, want [gamma alpha beta]", keys)
	}

	// An id from another parent is refused (query restricts by parent):
	// the parent itself is not its own child.
	if err := documents.Reorder(ctx, adminAccess(), &parent.ID, []int64{gamma.ID, parent.ID}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("foreign id = %v, want ErrConflict", err)
	}

	// Locked nodes refuse reordering.
	if _, err := documents.SetLocked(ctx, adminAccess(), gamma.ID, true); err != nil {
		t.Fatalf("lock: %v", err)
	}
	if err := documents.Reorder(ctx, adminAccess(), &parent.ID, []int64{beta.ID, gamma.ID, alpha.ID}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("locked reorder = %v, want ErrConflict", err)
	}
}

func ptrInt64(value int64) *int64 {
	return &value
}

func TestObjectGridListsUnpublishedWithSearchAndOrder(t *testing.T) {
	db := dbtest.New(t)
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "Korrekt-Pferd-42-Batterie!", "Editor", false)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	classes := store.NewObjectClasses(db.Queries())
	objects := store.NewObjects(db.Pool, db.Queries())
	versions := store.NewVersions(db.Queries())
	classService := service.NewClassServiceWithMigration(classes, objects)
	objectService := service.NewObjectService(objects, versions, classes)
	ctx := t.Context()

	if _, err := classService.Create(ctx, adminAccess(), "NewsArticle", "NewsArticle", json.RawMessage(newsClassDefinition)); err != nil {
		t.Fatalf("create class: %v", err)
	}

	if _, err := objectService.CreateObject(ctx, adminAccess(), user.ID, nil, "beta", "NewsArticle", jsonMap(t, `{"title": {"de": "Beta"}, "date": "2026-12-01"}`), 0); err != nil {
		t.Fatalf("create beta: %v", err)
	}
	if _, err := objectService.CreateObject(ctx, adminAccess(), user.ID, nil, "alpha", "NewsArticle", jsonMap(t, `{"title": {"de": "Alpha"}, "date": "2026-12-02"}`), 0); err != nil {
		t.Fatalf("create alpha: %v", err)
	}

	// Unpublished objects are included (unlike the template listing).
	grid, err := objectService.GridForStudio(ctx, adminAccess(), core.ObjectGridFilter{})
	if err != nil {
		t.Fatalf("grid: %v", err)
	}
	if grid.Total < 2 {
		t.Fatalf("total = %d, want >= 2", grid.Total)
	}

	// Search across data hits "Alpha".
	grid, err = objectService.GridForStudio(ctx, adminAccess(), core.ObjectGridFilter{Query: "Alpha"})
	if err != nil {
		t.Fatalf("grid search: %v", err)
	}
	if grid.Total != 1 {
		t.Fatalf("search total = %d, want 1", grid.Total)
	}

	// Order by class field.
	grid, err = objectService.GridForStudio(ctx, adminAccess(), core.ObjectGridFilter{Order: "title desc"})
	if err != nil {
		t.Fatalf("grid order: %v", err)
	}
	if len(grid.Items) < 2 || grid.Items[0].Key != "beta" {
		t.Fatalf("order by title desc = %+v, want beta first", grid.Items)
	}

	// Rights are enforced.
	if _, err := objectService.GridForStudio(ctx, noAccess(), core.ObjectGridFilter{}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("grid denied = %v, want ErrForbidden", err)
	}
}

func TestDocumentGridSearchTypeAndPagination(t *testing.T) {
	db := dbtest.New(t)
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "Korrekt-Pferd-42-Batterie!", "Editor", false)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	ctx := t.Context()
	site, err := documents.ListSites(ctx)
	if err != nil || len(site) == 0 {
		t.Fatalf("sites: %v (%d)", err, len(site))
	}
	siteID := site[0].ID
	for _, tc := range []struct{ key, typ string }{
		{"grid-alpha", "document"},
		{"grid-beta", "snippet"},
		{"grid-gamma", "document"},
	} {
		if _, err := documents.Create(ctx, adminAccess(), user.ID, core.NewDocument{
			SiteID: siteID, Key: tc.key, Type: tc.typ,
		}); err != nil {
			t.Fatalf("create %s: %v", tc.key, err)
		}
	}

	grid, err := documents.Grid(ctx, adminAccess(), "grid-", "", 1, 2)
	if err != nil {
		t.Fatalf("grid: %v", err)
	}
	if grid.Total != 3 || grid.Pages != 2 || len(grid.Items) != 2 {
		t.Fatalf("grid page1 = %+v, want total 3 pages 2 items 2", grid)
	}
	if grid.Items[0].Key != "grid-alpha" {
		t.Fatalf("first item = %s, want grid-alpha (path order)", grid.Items[0].Key)
	}

	grid, err = documents.Grid(ctx, adminAccess(), "grid-", "", 2, 2)
	if err != nil {
		t.Fatalf("grid page2: %v", err)
	}
	if len(grid.Items) != 1 || grid.Items[0].Key != "grid-gamma" {
		t.Fatalf("grid page2 = %+v, want [grid-gamma]", grid.Items)
	}

	grid, err = documents.Grid(ctx, adminAccess(), "grid-", "snippet", 1, 10)
	if err != nil {
		t.Fatalf("grid type filter: %v", err)
	}
	if grid.Total != 1 || grid.Items[0].Key != "grid-beta" {
		t.Fatalf("type grid = %+v, want [grid-beta]", grid.Items)
	}

	if _, err := documents.Grid(ctx, noAccess(), "", "", 1, 10); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("grid denied = %v, want ErrForbidden", err)
	}
}

// A settings save must keep the translation group: the query writes the
// column, and the editor payload does not carry it.
func TestUpdateSettingsKeepsTranslationGroup(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	languages := service.NewLanguageService(store.NewLanguages(db.Queries()))
	if _, err := languages.Create(ctx, adminAccess(), core.Language{Code: "en", Name: "English", Active: true}); err != nil {
		t.Fatalf("create language: %v", err)
	}
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	sites, err := documents.ListSites(ctx)
	if err != nil || len(sites) == 0 {
		t.Fatalf("list sites: %v", err)
	}
	german := mustDocument(t, documents, sites[0].ID, 0, nil, "ueber-uns", core.DocumentTypeDocument)
	english, err := documents.Create(ctx, adminAccess(), 0, core.NewDocument{SiteID: sites[0].ID, Key: "about-us", Type: core.DocumentTypeDocument, Language: "en"})
	if err != nil {
		t.Fatalf("create english: %v", err)
	}
	if err := documents.LinkTranslation(ctx, adminAccess(), german.ID, english.ID); err != nil {
		t.Fatalf("link translation: %v", err)
	}
	linked, err := documents.Get(ctx, adminAccess(), german.ID)
	if err != nil || linked == nil || linked.TranslationGroupID == nil {
		t.Fatalf("translation group not set: %+v (%v)", linked, err)
	}
	updated, err := documents.UpdateSettings(ctx, adminAccess(), german.ID, core.Document{Language: "de", SeoTitle: "Über uns"})
	if err != nil {
		t.Fatalf("update settings: %v", err)
	}
	if updated.TranslationGroupID == nil || *updated.TranslationGroupID != *linked.TranslationGroupID {
		t.Fatalf("settings save dropped the translation group: %v", updated.TranslationGroupID)
	}
}

func TestRegionalTranslationTree(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	a := adminAccess()
	if _, err := service.NewLanguageService(store.NewLanguages(db.Queries())).Create(ctx, a, core.Language{Code: "en_gb", Name: "English", Active: true}); err != nil {
		t.Fatal(err)
	}
	s := service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	u, err := auth.CreateUser(ctx, "editor", "editor@example.com", "Korrekt-Pferd-42-Batterie!", "Editor", false)
	if err != nil {
		t.Fatal(err)
	}
	uid := u.ID
	home := int64(1)
	de := mustDocument(t, s, 1, uid, &home, "DE", "document")
	en, err := s.Create(ctx, a, uid, core.NewDocument{SiteID: 1, ParentID: &home, Key: "EN", Language: "en_gb", Type: "document"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.LinkTranslation(ctx, a, de.ID, en.ID); err != nil {
		t.Fatal(err)
	}
	folder := mustDocument(t, s, 1, uid, &de.ID, "stories", "folder")
	first := mustDocument(t, s, 1, uid, &folder.ID, "first", "document")
	copied, err := s.CreateTranslation(ctx, a, uid, first.ID, "en_gb", true)
	if err != nil || copied.Path != "/EN/stories/first" {
		t.Fatal(copied.Path, err)
	}
	second := mustDocument(t, s, 1, uid, &folder.ID, "second", "document")
	rows := []core.DocumentEditable{{Name: "title", Type: "input", Data: json.RawMessage(`{"text":"Hallo"}`)}}
	if _, err = s.SaveEditables(ctx, a, uid, second.ID, rows); err != nil {
		t.Fatal(err)
	}
	transform := func(src core.Document, r []core.DocumentEditable) ([]core.DocumentEditable, error) {
		if src.ID == second.ID {
			if len(r) != 1 {
				t.Fatal(r)
			}
			r[0].Data = json.RawMessage(`{"text":"Hello"}`)
		}
		return r, nil
	}
	if _, _, err = s.TranslateBranch(ctx, noAccess(), uid, de.ID, "en_gb", true, en.ID, nil, transform); err == nil {
		t.Fatal("unauthorized tree")
	}
	if _, _, err = s.TranslateBranch(ctx, a, uid, de.ID, "en_gb", true, folder.ID, nil, transform); err == nil {
		t.Fatal("wrong target")
	}
	for range 2 {
		if _, _, err = s.TranslateBranch(ctx, a, uid, de.ID, "en_gb", true, en.ID, nil, transform); err != nil {
			t.Fatal(err)
		}
	}
	target, err := s.GetByPath(ctx, a, "/EN/stories/second")
	if err != nil || target == nil || target.Published || target.Language != "en_gb" {
		t.Fatal(target, err)
	}
	values, err := s.WorkingEditables(ctx, a, target.ID)
	if err != nil || len(values) != 1 || !strings.Contains(string(values[0].Data), "Hello") {
		t.Fatal(values, err)
	}
	members, err := s.Translations(ctx, a, second.ID)
	if err != nil || len(members) != 2 {
		t.Fatal(members, err)
	}
	if err = s.DetachTranslation(ctx, a, de.ID, target.ID); err == nil {
		t.Fatal("unrelated unlink")
	}
	if _, err = s.Publish(ctx, a, uid, second.ID, rows); err != nil {
		t.Fatal(err)
	}
	public, err := s.PublishedTranslations(ctx, second.ID)
	if err != nil || len(public) != 1 {
		t.Fatal(public, err)
	}
	if _, err = s.Publish(ctx, a, uid, target.ID, values); err != nil {
		t.Fatal(err)
	}
	public, err = s.PublishedTranslations(ctx, second.ID)
	if err != nil || len(public) != 2 {
		t.Fatal(public, err)
	}
	if err = s.DetachTranslation(ctx, a, second.ID, target.ID); err != nil {
		t.Fatal(err)
	}
	public, err = s.PublishedTranslations(ctx, second.ID)
	if err != nil || len(public) != 1 {
		t.Fatal(public, err)
	}
	if err = s.DetachTranslation(ctx, a, de.ID, en.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.TranslateBranch(ctx, a, uid, de.ID, "en_gb", true, en.ID, nil, transform); err != nil {
		t.Fatal(err)
	}
}
