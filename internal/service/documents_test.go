package service_test

// Link documents (editor-style), the recursive navigation and the
// publish flow of link/folder documents (ARCHITECTURE.md §5.3, §12).

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func newDocumentFixtures(t *testing.T) (*service.DocumentService, int64, int64) {
	t.Helper()
	db := dbtest.New(t)
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "s3cret-password", "Editor", false)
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

func TestCheckboxSavePublishAndRestore(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	document := mustDocument(t, documents, siteID, userID, nil, "checkbox", core.DocumentTypePage)
	ctx := t.Context()
	rows := []core.DocumentEditable{
		{Name: "enabled", Type: core.EditableTypeCheckbox, Data: json.RawMessage(`{"checked":true}`)},
		{Name: "plugin", Type: "checkbox", Data: json.RawMessage(`{"value":"custom"}`)},
	}
	version, err := documents.SaveEditables(ctx, adminAccess(), userID, document.ID, rows)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	rows[0].Data = json.RawMessage(`{"checked":false}`)
	if _, err := documents.Publish(ctx, adminAccess(), userID, document.ID, rows); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if _, err := documents.RestoreVersion(ctx, adminAccess(), userID, document.ID, version); err != nil {
		t.Fatalf("restore: %v", err)
	}
	restored, err := documents.WorkingEditables(ctx, adminAccess(), document.ID)
	if err != nil || len(restored) != 2 || restored[0].Type != core.EditableTypeCheckbox {
		t.Fatalf("restored = %+v, %v", restored, err)
	}
	var data map[string]any
	if err := json.Unmarshal(restored[0].Data, &data); err != nil || data["checked"] != true {
		t.Fatalf("restored checkbox = %s, %v", restored[0].Data, err)
	}
	if restored[1].Type != "checkbox" {
		t.Fatalf("plugin type changed: %+v", restored[1])
	}
	for _, invalid := range []string{`{"checked":"false"}`, `{"checked":null}`, `{}`, `[]`} {
		bad := []core.DocumentEditable{{Name: "enabled", Type: core.EditableTypeCheckbox, Data: json.RawMessage(invalid)}}
		if _, err := documents.SaveEditables(ctx, adminAccess(), userID, document.ID, bad); !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("save %s = %v", invalid, err)
		}
		if _, err := documents.Publish(ctx, adminAccess(), userID, document.ID, bad); !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("publish %s = %v", invalid, err)
		}
	}
}

func TestMultiselectAndTableSavePublishRestore(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	document := mustDocument(t, documents, siteID, userID, nil, "new-editables", core.DocumentTypePage)
	ctx := t.Context()
	rows := []core.DocumentEditable{
		{Name: "selection", Type: "core/multiselect", Data: json.RawMessage(`{"values":["b","a"]}`)},
		{Name: "table", Type: "core/table", Data: json.RawMessage(`{"data":[["a","b"]]}`)},
		{Name: "plugin", Type: "table", Data: json.RawMessage(`{"custom":true}`)},
	}
	version, err := documents.SaveEditables(ctx, adminAccess(), userID, document.ID, rows)
	if err != nil {
		t.Fatal(err)
	}
	rows[0].Data = json.RawMessage(`{"values":[]}`)
	rows[1].Data = json.RawMessage(`{"data":[]}`)
	if _, err := documents.Publish(ctx, adminAccess(), userID, document.ID, rows); err != nil {
		t.Fatal(err)
	}
	if _, err := documents.RestoreVersion(ctx, adminAccess(), userID, document.ID, version); err != nil {
		t.Fatal(err)
	}
	restored, err := documents.WorkingEditables(ctx, adminAccess(), document.ID)
	if err != nil || len(restored) != 3 {
		t.Fatalf("restore: %+v, %v", restored, err)
	}
	byName := make(map[string]core.DocumentEditable, len(restored))
	for _, row := range restored {
		byName[row.Name] = row
	}
	var selected struct {
		Values []string `json:"values"`
	}
	if err := json.Unmarshal(byName["selection"].Data, &selected); err != nil || len(selected.Values) != 2 || selected.Values[0] != "b" {
		t.Fatalf("selection: %s, %v", byName["selection"].Data, err)
	}
	var table struct {
		Data [][]string `json:"data"`
	}
	if err := json.Unmarshal(byName["table"].Data, &table); err != nil || len(table.Data) != 1 || len(table.Data[0]) != 2 || table.Data[0][1] != "b" {
		t.Fatalf("table: %s, %v", byName["table"].Data, err)
	}
	for _, bad := range []core.DocumentEditable{
		{Name: "selection", Type: "core/multiselect", Data: json.RawMessage(`{"values":[1]}`)},
		{Name: "table", Type: "core/table", Data: json.RawMessage(`{"data":[["a"],["b","c"]]}`)},
	} {
		if _, err := documents.SaveEditables(ctx, adminAccess(), userID, document.ID, []core.DocumentEditable{bad}); !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("save invalid %s: %v", bad.Type, err)
		}
		if _, err := documents.Publish(ctx, adminAccess(), userID, document.ID, []core.DocumentEditable{bad}); !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("publish invalid %s: %v", bad.Type, err)
		}
	}
}

func TestNumericDateSavePublishRestore(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	document := mustDocument(t, documents, siteID, userID, nil, "numeric-date", core.DocumentTypePage)
	ctx := t.Context()
	rows := []core.DocumentEditable{
		{Name: "number", Type: "core/numeric", Data: json.RawMessage(`"{\"value\":0}"`)},
		{Name: "date", Type: "core/date", Data: json.RawMessage(`"{\"value\":\"2024-02-29\"}"`)},
		{Name: "plugin", Type: "numeric", Data: json.RawMessage(`{"custom":true}`)},
	}
	version, err := documents.SaveEditables(ctx, adminAccess(), userID, document.ID, rows)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	rows[0].Data = json.RawMessage(`{"value":null}`)
	rows[1].Data = json.RawMessage(`{"value":"2025-01-01"}`)
	if _, err := documents.Publish(ctx, adminAccess(), userID, document.ID, rows); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if _, err := documents.RestoreVersion(ctx, adminAccess(), userID, document.ID, version); err != nil {
		t.Fatalf("restore: %v", err)
	}
	restored, err := documents.WorkingEditables(ctx, adminAccess(), document.ID)
	if err != nil || len(restored) != 3 {
		t.Fatalf("restore: %+v, %v", restored, err)
	}
	values := make(map[string]core.DocumentEditable, len(restored))
	for _, row := range restored {
		values[row.Name] = row
	}
	var number struct {
		Value *float64 `json:"value"`
	}
	if err := json.Unmarshal(values["number"].Data, &number); err != nil || number.Value == nil || *number.Value != 0 {
		t.Fatalf("restored number: %s, %v", values["number"].Data, err)
	}
	var date struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(values["date"].Data, &date); err != nil || date.Value != "2024-02-29" {
		t.Fatalf("restored date: %s, %v", values["date"].Data, err)
	}
	for _, bad := range []core.DocumentEditable{
		{Name: "number", Type: "core/numeric", Data: json.RawMessage(`{"value":"bad"}`)},
		{Name: "date", Type: "core/date", Data: json.RawMessage(`{"value":"2023-02-29"}`)},
	} {
		if _, err := documents.SaveEditables(ctx, adminAccess(), userID, document.ID, []core.DocumentEditable{bad}); !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("save invalid %s: %v", bad.Type, err)
		}
		if _, err := documents.Publish(ctx, adminAccess(), userID, document.ID, []core.DocumentEditable{bad}); !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("publish invalid %s: %v", bad.Type, err)
		}
	}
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

func TestLinkTargetOfFollowsRenames(t *testing.T) {
	documents, siteID, userID := newDocumentFixtures(t)
	ctx := t.Context()

	target := mustDocument(t, documents, siteID, userID, nil, "ziel", core.DocumentTypePage)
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
	root := mustDocument(t, documents, siteID, userID, nil, "main", core.DocumentTypePage)
	nested := mustDocument(t, documents, siteID, userID, &root.ID, "other", core.DocumentTypePage)
	target := mustDocument(t, documents, siteID, userID, &nested.ID, "target", core.DocumentTypePage)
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

	root := mustDocument(t, documents, siteID, userID, nil, "start", core.DocumentTypePage)
	// Make the root the site's Startseite so the navigation starts
	// below it (editor-style multi-site).
	if _, err := documents.UpdateSiteRoot(ctx, adminAccess(), siteID, &root.ID, []string{}, nil); err != nil {
		t.Fatalf("set site root: %v", err)
	}

	about := mustDocument(t, documents, siteID, userID, &root.ID, "ueber-uns", core.DocumentTypePage)
	team := mustDocument(t, documents, siteID, userID, &about.ID, "team", core.DocumentTypePage)
	external := mustDocument(t, documents, siteID, userID, &root.ID, "extern", core.DocumentTypeLink)
	if _, err := documents.UpdateSettings(ctx, adminAccess(), external.ID, core.Document{LinkTarget: "https://example.org", NavName: "Extern"}); err != nil {
		t.Fatalf("set link target: %v", err)
	}
	group := mustDocument(t, documents, siteID, userID, &root.ID, "gruppe", core.DocumentTypeFolder)
	groupChild := mustDocument(t, documents, siteID, userID, &group.ID, "gruppendetail", core.DocumentTypePage)
	hidden := mustDocument(t, documents, siteID, userID, &root.ID, "versteckt", core.DocumentTypePage)
	if _, err := documents.UpdateSettings(ctx, adminAccess(), hidden.ID, core.Document{NavHidden: true}); err != nil {
		t.Fatalf("hide page: %v", err)
	}

	// Publish everything the navigation should show.
	for _, id := range []int64{root.ID, about.ID, team.ID, external.ID, group.ID, groupChild.ID} {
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

	// Folders render as groups with their children.
	var groupSeen bool
	for _, entry := range entries {
		if entry.URL == "" && entry.Label != "" && len(entry.Children) == 1 && entry.Children[0].URL == "/start/gruppe/gruppendetail" {
			groupSeen = true
		}
	}
	if !groupSeen {
		t.Fatalf("folder group entry missing: %+v", entries)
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

	parent := mustDocument(t, documents, siteID, userID, nil, "start", core.DocumentTypePage)
	alpha := mustDocument(t, documents, siteID, userID, &parent.ID, "alpha", core.DocumentTypePage)
	beta := mustDocument(t, documents, siteID, userID, &parent.ID, "beta", core.DocumentTypePage)
	gamma := mustDocument(t, documents, siteID, userID, &parent.ID, "gamma", core.DocumentTypePage)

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
	user, err := auth.CreateUser(db.Ctx, "editor", "editor@example.com", "s3cret-password", "Editor", false)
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
	if _, err := objectService.GridForStudio(ctx, noAccess(), core.ObjectGridFilter{}); err != core.ErrForbidden {
		t.Fatalf("grid denied = %v, want ErrForbidden", err)
	}
}
