package bundlehost

// PatchDocumentSettings changes only the given settings (the former
// UpdateDocumentSettings wiped language, template, description …), and
// the directory host stays admin-only.

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestBundleHostPatchDocumentSettingsKeepsOtherFields(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	queries := db.Queries()
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, queries), store.NewVersions(queries))
	sites, err := documents.ListSites(ctx)
	if err != nil || len(sites) == 0 {
		t.Fatalf("sites: %v", err)
	}
	admin := core.UserAccess{IsAdmin: true}
	page, err := documents.Create(ctx, admin, 0, core.NewDocument{SiteID: sites[0].ID, Key: "seite", Type: core.DocumentTypeDocument, Language: "de"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := documents.UpdateSettings(ctx, admin, page.ID, core.Document{Language: "de", SeoTitle: "Alt", SeoDescription: "Beschreibung", NavName: "Nav"}); err != nil {
		t.Fatalf("seed settings: %v", err)
	}
	host := &Host{documents: documents}
	system := bundleaccess.System("test")

	title := "Neuer Titel"
	subject, header := "Order {{ Number }}", "Order\r\nBcc: other@example.test"
	if err := host.PatchDocumentSettings(ctx, system, page.ID, bundle.DocumentSettingsPatch{EmailSubject: &header}); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("subject with a line break = %v", err)
	}
	if err := host.PatchDocumentSettings(ctx, system, page.ID, bundle.DocumentSettingsPatch{EmailSubject: &subject}); err != nil {
		t.Fatal(err)
	}
	if stored, err := documents.Get(ctx, core.UserAccess{IsAdmin: true}, page.ID); err != nil || stored.EmailSubject != subject {
		t.Fatalf("subject = %+v, %v", stored, err)
	}
	if err := host.PatchDocumentSettings(ctx, system, page.ID, bundle.DocumentSettingsPatch{SeoTitle: &title}); err != nil {
		t.Fatalf("patch: %v", err)
	}
	got, err := documents.Get(ctx, admin, page.ID)
	if err != nil || got == nil {
		t.Fatalf("get: %v", err)
	}
	if got.SeoTitle != "Neuer Titel" || got.SeoDescription != "Beschreibung" || got.NavName != "Nav" || got.Language != "de" {
		t.Fatalf("patch changed other fields: %+v", got)
	}
	if err := host.UpdateDocumentSettings(ctx, system, page.ID, "T", "N"); err != nil {
		t.Fatalf("update settings: %v", err)
	}
	got, _ = documents.Get(ctx, admin, page.ID)
	if got.SeoDescription != "Beschreibung" || got.Language != "de" {
		t.Fatalf("UpdateDocumentSettings wiped settings: %+v", got)
	}
	user := bundleaccess.FromUser(core.UserAccess{UserID: 42})
	if err := host.PatchDocumentSettings(ctx, user, page.ID, bundle.DocumentSettingsPatch{SeoTitle: &title}); err == nil {
		t.Fatal("user without rights patched the settings")
	}
	if err := host.PatchDocumentSettings(ctx, bundle.Access{}, page.ID, bundle.DocumentSettingsPatch{SeoTitle: &title}); !errors.Is(err, bundle.ErrNoAccess) {
		t.Fatalf("zero access: %v", err)
	}
}

func TestBundleHostDirectoryIsAdminOnly(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	queries := db.Queries()
	auth := service.NewAuthService(store.NewUsers(queries), store.NewAccess(queries))
	user, err := auth.CreateUser(ctx, "redaktion", "redaktion@example.com", "Korrekt-Pferd-42-Batterie!", "Redaktion", false)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	roles := store.NewRoles(db.Pool, queries)
	role, err := roles.Create(ctx, "KI-Bilder", "", nil)
	if err != nil {
		t.Fatalf("create role: %v", err)
	}
	if err := roles.AssignUser(ctx, user.ID, role.ID); err != nil {
		t.Fatalf("assign: %v", err)
	}
	host := &Host{users: store.NewUsers(queries), roles: roles}
	self := bundleaccess.FromUser(core.UserAccess{UserID: user.ID})
	if _, _, err := host.Directory(ctx, self); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("non-admin directory: %v", err)
	}
	ids, err := host.UserRoleIDs(ctx, self, user.ID)
	if err != nil || len(ids) != 1 || ids[0] != role.ID {
		t.Fatalf("own role ids = %v (%v)", ids, err)
	}
	if _, err := host.UserRoleIDs(ctx, self, user.ID+1); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("foreign role ids: %v", err)
	}
	users, roleList, err := host.Directory(ctx, bundleaccess.FromUser(core.UserAccess{UserID: 1, IsAdmin: true}))
	if err != nil || len(users) == 0 || len(roleList) == 0 {
		t.Fatalf("admin directory: %d users, %d roles (%v)", len(users), len(roleList), err)
	}
}
