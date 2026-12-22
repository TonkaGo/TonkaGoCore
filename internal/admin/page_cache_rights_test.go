package admin

import (
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"testing"
)

func TestStudioCacheRights(t *testing.T) {
	u := core.UserAccess{
		Sites: &core.SitePolicy{
			Roles:       map[int64]map[int64]bool{1: {11: true}, 2: {22: true}},
			Permissions: map[string][]int64{service.PermissionSettingsManage: {2}},
			Roots:       []core.SiteBoundary{{ID: 11, Path: "/a"}, {ID: 22, Path: "/a/b"}},
		},
		GlobalPermissions: map[string]bool{service.PermissionSettingsManage: true},
		Workspaces:        []core.WorkspaceGrant{{RoleID: 1, ElementType: core.ElementDocument, PathPrefix: "/", Rights: core.RightsAll}, {RoleID: 2, ElementType: core.ElementDocument, PathPrefix: "/", Rights: core.PathRights{View: true}}},
	}
	check := func(id int64, path string, wantPage, wantSite bool) {
		t.Helper()
		a, b := pageCacheRights(u, &core.Document{SiteID: id, Path: path})
		if a != wantPage || b != wantSite {
			t.Fatal(path, a, b)
		}
	}
	check(11, "/a", true, false)
	check(22, "/a/b", false, false)
	check(11, "/a/b", false, false)
	u.Workspaces[1].Rights = core.RightsAll
	check(22, "/a/b", true, true)
}
