package tonkago

import (
	"errors"
	"testing"

	"github.com/tonkago/tonkago/bundle"
	"github.com/tonkago/tonkago/internal/bundleaccess"
	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func TestBundleSiteSelectionRespectsWorkspaces(t *testing.T) {
	db := dbtest.New(t)
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	host := &bundleHost{documents: documents}
	var userID, siteID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO users (username,email,password_hash,display_name) VALUES ('w','w@example.test','x','W') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `SELECT id FROM sites ORDER BY id LIMIT 1`).Scan(&siteID); err != nil {
		t.Fatal(err)
	}
	admin := core.UserAccess{UserID: userID, IsAdmin: true}

	create := func(key string, parent *int64) core.Document {
		doc, err := documents.Create(db.Ctx, admin, userID, core.NewDocument{SiteID: siteID, ParentID: parent, Key: key, Type: core.DocumentTypeDocument, Language: "de"})
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	root := create("region", nil)
	a := create("shop", &root.ID)
	b := create("shopping", &root.ID)
	child := create("catalog", &a.ID)
	site, err := documents.CreateSite(db.Ctx, admin, a.ID, service.SiteUpdate{})
	if err != nil {
		t.Fatal(err)
	}
	parentSite, err := documents.CreateSite(db.Ctx, admin, root.ID, service.SiteUpdate{})
	if err != nil {
		t.Fatal(err)
	}
	editor := bundleaccess.FromUser(core.UserAccess{UserID: userID, Workspaces: []core.WorkspaceGrant{{ElementType: core.ElementDocument, PathPrefix: a.Path, Rights: core.PathRights{View: true, Save: true}}}})
	for _, tc := range []struct {
		access bundle.Access
		key    string
		total  int64
	}{
		{editor, site.Key, 2}, {editor, parentSite.Key, 0}, {editor, "unknown", 0}, {editor, "", 2}, {bundleaccess.FromUser(admin), parentSite.Key, 2},
	} {
		page, err := host.ListDocuments(db.Ctx, tc.access, bundle.DocumentFilter{SiteKey: tc.key, IncludeSite: true, PerPage: 1})
		if err != nil || page.Total != tc.total || len(page.Items) > 1 {
			t.Fatalf("%s: %+v %v", tc.key, page, err)
		}
		if tc.total > 0 && (len(page.Items) != 1 || (tc.key != "" && page.Items[0].SiteKey != tc.key)) {
			t.Fatal(page)
		}
	}
	if err := host.UpdateDocumentSettings(db.Ctx, editor, child.ID, "Updated", "Catalog"); err != nil {
		t.Fatal(err)
	}
	if err := host.UpdateDocumentSettings(db.Ctx, editor, b.ID, "Denied", "Denied"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("other site: %v", err)
	}
	if err := host.PublishDocument(db.Ctx, editor, child.ID, nil); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("publish: %v", err)
	}
}
