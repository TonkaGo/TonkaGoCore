package bundlehost

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/eventbus"
	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestBundleSiteSelectionRespectsWorkspaces(t *testing.T) {
	db := dbtest.New(t)
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	host := &Host{documents: documents}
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
	host.bus = eventbus.New(db.Pool)
	host.key = "example"
	documents.SetHooks(eventHooks{registry: hooks.NewRegistry(), bus: host.bus})
	if err := host.UpdateDocumentSettings(eventbus.WithOrigin(db.Ctx, "flow", 2), editor, child.ID, "Updated", "Catalog"); err != nil {
		t.Fatal(err)
	}
	if err := host.UpdateDocumentSettings(db.Ctx, editor, b.ID, "Denied", "Denied"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("other site: %v", err)
	}
	if err := host.PublishDocument(db.Ctx, editor, child.ID, nil); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("publish: %v", err)
	}

	logged, err := host.bus.List(db.Ctx, eventbus.Filter{})
	if err != nil || len(logged) != 1 {
		t.Fatalf("visible events: %+v %v", logged, err)
	}
	saved := logged[0]
	if saved.Name != "document.save" || saved.Source != "bundle" || saved.Data["bundle"] != "example" || saved.Data["operation"] != "PatchDocumentSettings" || saved.Data["site_key"] != site.Key || saved.UserID != userID || saved.ElementID != child.ID || saved.Origin != "flow" || saved.Depth != 2 {
		t.Fatalf("save attribution: %+v", saved)
	}
	denied, err := host.bus.List(db.Ctx, eventbus.Filter{Name: "security.bundle_denied", Security: true})
	if err != nil || len(denied) != 2 || denied[0].UserID != userID || denied[0].Data["operation"] != "PublishDocument" || denied[1].Data["operation"] != "PatchDocumentSettings" {
		t.Fatalf("denials: %+v %v", denied, err)
	}
	raw, _ := json.Marshal(append(denied, saved))
	if strings.Contains(string(raw), "Updated") || strings.Contains(string(raw), "Denied") {
		t.Fatal("input values in log")
	}
	roles := store.NewRoles(db.Pool, db.Queries())
	role, err := roles.Create(db.Ctx, "limited", "", []string{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(db.Ctx, "INSERT INTO user_roles (user_id,role_id) VALUES ($1,$2)", userID, role.ID); err != nil {
		t.Fatal(err)
	}
	if err := roles.AddWorkspace(db.Ctx, role.ID, core.WorkspaceGrant{PathPrefix: "/", ElementType: core.ElementDocument, Rights: core.RightsAll}); err != nil {
		t.Fatal(err)
	}
	scope := core.SiteScopePrefix + strconv.FormatInt(site.ID, 10)
	if err := roles.SetPermissions(db.Ctx, role.ID, []string{scope, "example.edit", service.PermissionThemeFiles}); err != nil {
		t.Fatal(err)
	}
	// Background jobs resolve the owner's current permissions on each run.
	users := store.NewUsers(db.Queries())
	host.auth = service.NewAuthService(users, store.NewAccess(db.Queries()))
	load := func(t *testing.T) bundle.Access {
		t.Helper()
		caller, err := host.UserAccess(db.Ctx, userID)
		if err != nil || caller.UserID() != userID || caller.IsSystem() {
			t.Fatalf("background identity: user %d, error %v", caller.UserID(), err)
		}
		return caller
	}
	scoped := load(t)
	roots, err := documents.ListRoots(db.Ctx, bundleaccess.Core(scoped))
	if err != nil || len(roots) != 1 || roots[0].ID != a.ID {
		t.Fatal("site tree", roots, err)
	}
	if !scoped.HasSiteKey("example.edit", site.Key) || scoped.HasSiteKey("example.edit", parentSite.Key) || scoped.HasSite("example.edit", 0) {
		t.Fatal("unexpected site grants")
	}
	page, err := host.ListDocuments(db.Ctx, scoped, bundle.DocumentFilter{})
	if err != nil || page.Total != 2 {
		t.Fatal(page, err)
	}
	if _, err := host.GetDocument(db.Ctx, scoped, b.ID); !errors.Is(err, core.ErrForbidden) {
		t.Fatal(err)
	}
	files, dir, _, _ := projectFilesFixture(t)
	host.projectFiles = files.projectFiles
	if _, _, err := host.ThemeAccess(db.Ctx, scoped, b.ID); !errors.Is(err, core.ErrForbidden) {
		t.Fatal(err)
	}
	target, key, err := host.ThemeAccess(db.Ctx, scoped, child.ID)
	if err != nil || key != site.Key {
		t.Fatal(key, err)
	}
	if _, exists, err := host.ReadThemeSource(db.Ctx, target, "templates/site/layout.html"); err != nil || !exists {
		t.Fatal("inherited layout", err)
	}
	if _, exists, err := host.ReadProjectFile(db.Ctx, target, "templates/site/layout.html"); err != nil || exists {
		t.Fatal("inheritance is not an override", err)
	}
	if _, _, err := host.ReadThemeSource(db.Ctx, target, "bricks/test/render.html"); !errors.Is(err, core.ErrForbidden) {
		t.Fatal("shared brick", err)
	}
	change := []bundle.ProjectFileChange{{Path: "templates/site/documents/test.html", Content: "<h1>Scoped</h1>"}}
	if err := host.ApplyProjectFiles(db.Ctx, scoped, change); !errors.Is(err, core.ErrForbidden) {
		t.Fatal(err)
	}
	if err := host.ApplyProjectFiles(db.Ctx, target, change); err != nil {
		t.Fatal(err)
	}
	themes, err := host.bus.List(db.Ctx, eventbus.Filter{Name: "security.bundle_theme", Security: true})
	if err != nil || len(themes) != 1 || themes[0].Data["site_key"] != site.Key || themes[0].UserID != userID {
		t.Fatalf("theme attribution: %+v %v", themes, err)
	}
	raw, _ = json.Marshal(themes)
	if strings.Contains(string(raw), "Scoped") {
		t.Fatal("template content in log")
	}
	if _, err := os.Stat(filepath.Join(dir, "sites", site.Key, "site/documents/test.html")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "site/documents/test.html")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("shared template changed")
	}
	t.Run("independent roles across nested sites", func(t *testing.T) {
		reader, err := roles.Create(db.Ctx, "reader", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		otherScope := core.SiteScopePrefix + strconv.FormatInt(parentSite.ID, 10)
		if err := roles.SetPermissions(db.Ctx, reader.ID, []string{otherScope, "example.read"}); err != nil {
			t.Fatal(err)
		}
		if err := roles.AddWorkspace(db.Ctx, reader.ID, core.WorkspaceGrant{PathPrefix: "/", ElementType: core.ElementDocument, Rights: core.PathRights{View: true}}); err != nil {
			t.Fatal(err)
		}
		if err := roles.AssignUser(db.Ctx, userID, reader.ID); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := roles.UnassignUser(db.Ctx, userID, reader.ID); err != nil {
				t.Error(err)
			}
		})

		ids := []int64{child.ID, b.ID}
		if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO document_editables(document_id,name,type,data)
 SELECT id,'body','input',jsonb_build_object('text',path) FROM documents WHERE id=ANY($1)`, ids); err != nil {
			t.Fatal(err)
		}
		current := load(t)
		for _, tc := range []struct {
			permission      string
			visible, hidden int64
		}{
			{"example.edit", child.ID, b.ID}, {"example.read", b.ID, child.ID},
		} {
			access := current.ForSitePermission(tc.permission)
			batch, err := host.DocumentEditablesBatch(db.Ctx, access, ids)
			if err != nil || len(batch) != 1 || len(batch[tc.visible]) != 1 {
				t.Fatalf("%s batch: %v %v", tc.permission, batch, err)
			}
			if _, err := host.GetDocument(db.Ctx, access, tc.hidden); !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("%s hidden document: %v", tc.permission, err)
			}
		}
		if err := host.UpdateDocumentSettings(db.Ctx, current, b.ID, "Blocked", "Blocked"); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("view-only role saved a document: %v", err)
		}
		if err := host.UpdateDocumentSettings(db.Ctx, current, child.ID, "Allowed", "Allowed"); err != nil {
			t.Fatal(err)
		}
		if err := roles.SetPermissions(db.Ctx, role.ID, []string{scope}); err != nil {
			t.Fatal(err)
		}
		revoked := load(t).ForSitePermission("example.edit")
		if _, err := host.GetDocument(db.Ctx, revoked, child.ID); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("revoked feature: %v", err)
		}
	})
	if err := roles.SetPermissions(db.Ctx, role.ID, []string{"example.edit"}); err != nil {
		t.Fatal(err)
	}
	unrestricted := load(t)
	if !unrestricted.HasSite("example.edit", 0) || unrestricted.Has(service.PermissionThemeFiles) {
		t.Fatal("permission replacement")
	}
	if _, err := host.GetDocument(db.Ctx, unrestricted, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := users.Update(db.Ctx, userID, "w@example.test", "W", "de", false); err != nil {
		t.Fatal(err)
	}
	if _, err := host.UserAccess(db.Ctx, userID); !errors.Is(err, bundle.ErrNoAccess) {
		t.Fatalf("inactive owner: %v", err)
	}
}
