package core

import "testing"

func TestSiteRolesCombineWithoutWideningFeatureGrants(t *testing.T) {
	u := UserAccess{
		Sites: &SitePolicy{
			Roles:       map[int64]map[int64]bool{1: {11: true}, 2: {22: true}},
			Permissions: map[string][]int64{"example.edit": {1}, "settings.manage": {2}},
			Roots:       []SiteBoundary{{11, "a", "/a"}, {22, "b", "/a/b"}},
		},
		GlobalPermissions: map[string]bool{"example.edit": true, "settings.manage": true},
		Workspaces: []WorkspaceGrant{
			{RoleID: 1, ElementType: ElementDocument, PathPrefix: "/", Rights: RightsAll},
			{RoleID: 2, ElementType: ElementDocument, PathPrefix: "/", Rights: PathRights{View: true}},
		},
	}
	if u.HasPermission("settings.manage") || u.AllowsSite("example.edit", 22) || u.AllowsSite("example.edit", 0) {
		t.Fatal("scope widened")
	}
	if !u.Allows(ElementDocument, "/a/b", RightView) || u.Allows(ElementDocument, "/a/b", RightSave) || !u.Allows(ElementDocument, "/a/beta", RightSave) {
		t.Fatal("nested role")
	}
	narrowed := u.ForSitePermission("example.edit")
	if narrowed.Allows(ElementDocument, "/a/b", RightView) || !narrowed.Allows(ElementDocument, "/a", RightSave) {
		t.Fatal("feature scope")
	}
	if !u.Allows(ElementDocument, "/a/b", RightView) {
		t.Fatal("caller mutated")
	}
	u.Sites.Permissions["example.edit"] = []int64{1, 3}
	if !u.AllowsSite("example.edit", 0) {
		t.Fatal("unrestricted second role")
	}
	u.Sites.Roots = nil
	if u.Allows(ElementDocument, "/a", RightSave) {
		t.Fatal("missing root")
	}
}
