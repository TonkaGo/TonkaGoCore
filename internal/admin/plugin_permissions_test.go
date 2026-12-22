package admin_test

// Fine-grained bundle rights: AnyPermissions opens the plugin area,
// navigation entries carry their own permission, the generated module
// is rendered per user and the roles editor groups the catalog.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestPluginAnyPermissionsAndFilteredNavigation(t *testing.T) {
	db := dbtest.New(t)
	state := spaState(t, db, "")
	state.Settings = service.NewSettingsService(store.NewSettings(db.Queries()))
	for _, lang := range []string{"en", "de"} {
		if _, err := state.Settings.InstallCatalog(db.Ctx, []core.Translation{
			{Domain: "studio", Language: lang, Key: "bundle.multi.Images", Text: "edited-images"},
			{Domain: "studio", Language: lang, Key: "bundle.multi.Code", Text: "edited-code"},
		}, false); err != nil {
			t.Fatal(err)
		}
	}
	handler := admin.Router(state, nil,
		admin.PluginRegistration{
			Key: "multi", Name: "Multi", Version: "1.0.0",
			AnyPermissions:  []string{"multi.images", "multi.code"},
			PermissionGroup: "KI",
			PermissionCatalog: []admin.PluginPermission{
				{Key: "multi.images", Label: "Bilder", Description: "Bilder bearbeiten"},
				{Key: "multi.code", Label: "Code"},
			},
			Navigation: []admin.PluginNavigationItem{
				{Key: "images", Label: "Bilder", Route: "/images", Permission: "multi.images"},
				{Key: "code", Label: "Code", Route: "/code", Permission: "multi.code"},
				{Key: "help", Label: "Hilfe", Route: "/help"},
			},
			StudioModule: "/integration.js",
			IntegrationJS: func(access core.UserAccess, translate func(string) string) string {
				if access.HasPermission("multi.code") {
					return translate("Code")
				}
				return translate("Images")
			},
			Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, "multi-ok")
			}),
		},
	)
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	const password = "Korrekt-Pferd-42-Batterie!"
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", password, "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	painter, err := auth.CreateUser(db.Ctx, "painter", "painter@example.com", password, "Painter", false)
	if err != nil {
		t.Fatalf("create painter: %v", err)
	}
	if _, err := auth.CreateUser(db.Ctx, "plain", "plain@example.com", password, "Plain", false); err != nil {
		t.Fatalf("create plain: %v", err)
	}
	roles := store.NewRoles(db.Pool, db.Queries())
	role, err := roles.Create(db.Ctx, "Bilder", "", nil)
	if err != nil {
		t.Fatalf("create role: %v", err)
	}
	if err := roles.SetPermissions(db.Ctx, role.ID, []string{"multi.images"}); err != nil {
		t.Fatalf("set permissions: %v", err)
	}
	if err := roles.AssignUser(db.Ctx, painter.ID, role.ID); err != nil {
		t.Fatalf("assign role: %v", err)
	}
	adminCookie, _ := loginAs(t, handler, "admin", password)
	painterCookie, _ := loginAs(t, handler, "painter", password)
	plainCookie, _ := loginAs(t, handler, "plain", password)

	get := func(cookie, target string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, target, nil)
		request.Header.Set("Cookie", cookie)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}

	if got := get(painterCookie, "/admin/plugins/multi/index"); got.Code != http.StatusOK {
		t.Fatalf("painter GET = %d, want 200 (one of AnyPermissions)", got.Code)
	}
	if got := get(plainCookie, "/admin/plugins/multi/index"); got.Code != http.StatusForbidden {
		t.Fatalf("plain GET = %d, want 403", got.Code)
	}
	if got := get(painterCookie, "/admin/plugins/multi/integration.js"); got.Body.String() != "edited-images" {
		t.Fatalf("painter module = %q, want the images-only module", got.Body.String())
	}
	if got := get(adminCookie, "/admin/plugins/multi/integration.js"); got.Body.String() != "edited-code" {
		t.Fatalf("admin module = %q, want the full module", got.Body.String())
	}

	var plugins []struct {
		Key        string `json:"key"`
		Navigation []struct {
			Key string `json:"key"`
		} `json:"navigation"`
	}
	list := get(painterCookie, "/admin/api/v1/plugins")
	if err := json.Unmarshal(list.Body.Bytes(), &plugins); err != nil || len(plugins) != 1 {
		t.Fatalf("painter plugins = %s (%v)", list.Body.String(), err)
	}
	var keys []string
	for _, item := range plugins[0].Navigation {
		keys = append(keys, item.Key)
	}
	if strings.Join(keys, ",") != "images,help" {
		t.Fatalf("painter navigation = %v, want images,help", keys)
	}
	list = get(plainCookie, "/admin/api/v1/plugins")
	if strings.Contains(list.Body.String(), "multi") {
		t.Fatalf("plain user sees the plugin: %s", list.Body.String())
	}

	var catalog []service.RolePermission
	response := get(adminCookie, "/admin/api/v1/permissions")
	if err := json.Unmarshal(response.Body.Bytes(), &catalog); err != nil {
		t.Fatalf("catalog: %v", err)
	}
	found := false
	for _, entry := range catalog {
		if entry.Key == "multi.images" {
			found = entry.Group == "KI" && entry.Label == "Bilder" && entry.Description == "Bilder bearbeiten"
		}
	}
	if !found {
		t.Fatalf("catalog lacks the grouped multi.images entry: %s", response.Body.String())
	}
}

func TestPluginManifestSiteScope(t *testing.T) {
	db := dbtest.New(t)
	ctx := db.Ctx
	state := spaState(t, db, "")
	const password = "Korrekt-Pferd-42-Batterie!"
	editor, err := state.Auth.CreateUser(ctx, "editor", "editor@example.com", password, "Editor", false)
	if err != nil {
		t.Fatal(err)
	}
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	adminAccess := core.UserAccess{UserID: editor.ID, IsAdmin: true}
	siteFor := func(key string) (int64, string) {
		root, err := documents.Create(ctx, adminAccess, editor.ID, core.NewDocument{SiteID: 1, Key: key, Type: core.DocumentTypeDocument, Language: "de"})
		if err != nil {
			t.Fatal(err)
		}
		site, err := documents.CreateSite(ctx, adminAccess, root.ID, service.SiteUpdate{})
		if err != nil {
			t.Fatal(err)
		}
		return site.ID, root.Path
	}
	a, pathA := siteFor("shop")
	b, pathB := siteFor("shopping")
	roles := store.NewRoles(db.Pool, db.Queries())
	grant := func(name string, permissions ...string) int64 {
		role, err := roles.Create(ctx, name, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := roles.SetPermissions(ctx, role.ID, permissions); err != nil {
			t.Fatal(err)
		}
		if err := roles.AssignUser(ctx, editor.ID, role.ID); err != nil {
			t.Fatal(err)
		}
		return role.ID
	}
	scopeA, scopeB := core.SiteScopePrefix+strconv.FormatInt(a, 10), core.SiteScopePrefix+strconv.FormatInt(b, 10)
	broad := grant("editor", "example.open", service.PermissionThemeFiles)
	if err := roles.AddWorkspace(ctx, broad, core.WorkspaceGrant{ElementType: core.ElementDocument, PathPrefix: "/", Rights: core.RightsAll}); err != nil {
		t.Fatal(err)
	}
	required := grant("required", "example.use", scopeA)
	choice := grant("choice", "example.images", scopeA)
	var caller bundle.Access
	handler := admin.Router(state, nil, admin.PluginRegistration{
		Key: "example", Name: "Example", Version: "1.0.0",
		Permissions:    []string{"example.use", "example.open"},
		AnyPermissions: []string{"example.text", "example.images"},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var ok bool
			caller, ok = bundle.RequestAccess(r)
			if !ok {
				t.Error("missing request identity")
			}
			w.WriteHeader(http.StatusOK)
		}),
	})
	cookie, _ := loginAs(t, handler, "editor", password)
	check := func(wantA, wantB bool) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/admin/plugins/example/index", nil)
		req.Header.Set("Cookie", cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || caller.UserID() != editor.ID {
			t.Fatalf("plugin response: %d %s", rec.Code, rec.Body.String())
		}
		user := bundleaccess.Core(caller)
		if user.Allows(core.ElementDocument, pathA, core.RightSave) != wantA || user.Allows(core.ElementDocument, pathB, core.RightSave) != wantB ||
			caller.HasSite(service.PermissionThemeFiles, a) != wantA || caller.HasSite(service.PermissionThemeFiles, b) != wantB || caller.HasSite(service.PermissionThemeFiles, 0) {
			t.Fatalf("unexpected document or theme scope, want A=%v B=%v", wantA, wantB)
		}
	}
	check(true, false)
	if err := roles.SetPermissions(ctx, choice, []string{"example.text", scopeB}); err != nil {
		t.Fatal(err)
	}
	check(false, false)
	if err := roles.SetPermissions(ctx, required, []string{"example.use", scopeB}); err != nil {
		t.Fatal(err)
	}
	check(false, true)
	if caller.ForSitePermission("example.images").HasSite(service.PermissionThemeFiles, b) {
		t.Fatal("missing action right granted")
	}
}
