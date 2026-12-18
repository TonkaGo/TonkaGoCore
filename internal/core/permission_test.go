package core

import "testing"

func testRights(list, view, create, save bool) PathRights {
	return PathRights{List: list, View: view, Create: create, Save: save}
}

func testGrant(roleID int64, elementType ElementType, prefix string, rights PathRights) WorkspaceGrant {
	return WorkspaceGrant{
		RoleID:      roleID,
		ElementType: elementType,
		PathPrefix:  prefix,
		Rights:      rights,
	}
}

func TestAdminAllowsEverything(t *testing.T) {
	access := UserAccess{IsAdmin: true}
	if !access.HasPermission("users.manage") {
		t.Fatal("admin must have users.manage")
	}
	if got := access.RightsFor(ElementDocument, "/anything"); got != RightsAll {
		t.Fatalf("rights_for = %+v, want all", got)
	}
	if !access.Allows(ElementAsset, "/deep/path", RightDelete) {
		t.Fatal("admin must be allowed to delete")
	}
}

func TestNoGrantMeansDefaultDeny(t *testing.T) {
	var access UserAccess
	if access.HasPermission("users.manage") {
		t.Fatal("empty access must not have permissions")
	}
	if got := access.RightsFor(ElementDocument, "/news"); got != RightsNone {
		t.Fatalf("rights_for = %+v, want none", got)
	}
}

func TestGlobalPermissionsAreIndependentOfPaths(t *testing.T) {
	access := UserAccess{GlobalPermissions: map[string]bool{"assets.upload": true}}
	if !access.HasPermission("assets.upload") {
		t.Fatal("granted permission must be visible")
	}
	if access.HasPermission("users.manage") {
		t.Fatal("ungranted permission must stay denied")
	}
}

func TestRootGrantAppliesToEveryPath(t *testing.T) {
	workspaces := []WorkspaceGrant{
		testGrant(1, ElementDocument, "/", testRights(true, true, false, false)),
	}
	if !ResolvePathRights(workspaces, ElementDocument, "/").List {
		t.Fatal("root grant must apply to /")
	}
	if !ResolvePathRights(workspaces, ElementDocument, "/a/b").View {
		t.Fatal("root grant must apply to /a/b")
	}
}

func TestLongestPrefixWinsPerRole(t *testing.T) {
	workspaces := []WorkspaceGrant{
		testGrant(1, ElementDocument, "/", testRights(true, true, true, true)),
		testGrant(1, ElementDocument, "/news", testRights(true, true, false, false)),
	}
	resolved := ResolvePathRights(workspaces, ElementDocument, "/news/2026")
	if !resolved.View {
		t.Fatal("/news grant must grant view")
	}
	if resolved.Create || resolved.Save {
		t.Fatalf("longest prefix /news must win over /: %+v", resolved)
	}
}

func TestSpecificPrefixCanRevokeWithinARole(t *testing.T) {
	workspaces := []WorkspaceGrant{
		testGrant(1, ElementDocument, "/news", testRights(true, true, true, true)),
		testGrant(1, ElementDocument, "/news/secret", RightsNone),
	}
	resolved := ResolvePathRights(workspaces, ElementDocument, "/news/secret/x")
	if resolved != RightsNone {
		t.Fatalf("revoking prefix must win: %+v", resolved)
	}
}

func TestRightsAreUnionedAcrossRoles(t *testing.T) {
	workspaces := []WorkspaceGrant{
		testGrant(1, ElementDocument, "/news", testRights(true, true, false, false)),
		testGrant(2, ElementDocument, "/news/2026", testRights(false, false, true, true)),
	}
	resolved := ResolvePathRights(workspaces, ElementDocument, "/news/2026/a")
	if !resolved.List || !resolved.View || !resolved.Create || !resolved.Save {
		t.Fatalf("rights of both roles must be unioned: %+v", resolved)
	}
}

func TestPrefixMustRespectSegmentBoundaries(t *testing.T) {
	workspaces := []WorkspaceGrant{
		testGrant(1, ElementDocument, "/news", RightsAll),
	}
	if got := ResolvePathRights(workspaces, ElementDocument, "/newsletter"); got != RightsNone {
		t.Fatalf("/newsletter must not match /news: %+v", got)
	}
	if got := ResolvePathRights(workspaces, ElementDocument, "/news/2026"); got != RightsAll {
		t.Fatalf("/news/2026 must match /news: %+v", got)
	}
}

func TestElementTypesAreIsolated(t *testing.T) {
	workspaces := []WorkspaceGrant{
		testGrant(1, ElementAsset, "/media", RightsAll),
	}
	if got := ResolvePathRights(workspaces, ElementDocument, "/media"); got != RightsNone {
		t.Fatalf("document grants must not apply to assets: %+v", got)
	}
	if got := ResolvePathRights(workspaces, ElementAsset, "/media"); got != RightsAll {
		t.Fatalf("asset grant must apply: %+v", got)
	}
}

func TestTrailingSlashesAndMissingLeadingSlashAreNormalized(t *testing.T) {
	workspaces := []WorkspaceGrant{
		testGrant(1, ElementDocument, "/news/", RightsAll),
	}
	if got := ResolvePathRights(workspaces, ElementDocument, "news/2026/"); got != RightsAll {
		t.Fatalf("normalization must make the paths match: %+v", got)
	}
}

func TestElementTypeParsingRoundtrip(t *testing.T) {
	for _, element := range []ElementType{ElementDocument, ElementAsset, ElementObject} {
		parsed, err := ParseElementType(string(element))
		if err != nil {
			t.Fatalf("ParseElementType(%q): %v", element, err)
		}
		if parsed != element {
			t.Fatalf("ParseElementType(%q) = %q", element, parsed)
		}
		if string(element) != string(parsed) {
			t.Fatalf("string roundtrip failed for %q", element)
		}
	}
	if _, err := ParseElementType("unknown"); err == nil {
		t.Fatal("unknown element type must be an error")
	}
}

func TestEmptyPathIsTreatedAsRoot(t *testing.T) {
	workspaces := []WorkspaceGrant{
		testGrant(1, ElementDocument, "/", testRights(true, true, false, false)),
	}
	if got := ResolvePathRights(workspaces, ElementDocument, ""); got != testRights(true, true, false, false) {
		t.Fatalf("empty path must normalize to /: %+v", got)
	}
	narrow := []WorkspaceGrant{
		testGrant(1, ElementDocument, "/news", RightsAll),
	}
	if got := ResolvePathRights(narrow, ElementDocument, ""); got != RightsNone {
		t.Fatalf("empty path must not match /news: %+v", got)
	}
}

// Interior double slashes are not collapsed; matching stays segment-based.
// The documented behaviour: /news//secret does not match the narrower
// /news/secret revoke prefix.
func TestInteriorDoubleSlashesKeepSegmentMatching(t *testing.T) {
	workspaces := []WorkspaceGrant{
		testGrant(1, ElementDocument, "/news", RightsAll),
	}
	if got := ResolvePathRights(workspaces, ElementDocument, "/news//2026"); got != RightsAll {
		t.Fatalf("grant on /news must match /news//2026: %+v", got)
	}
	escape := []WorkspaceGrant{
		testGrant(1, ElementDocument, "/", RightsAll),
		testGrant(1, ElementDocument, "/news/secret", RightsNone),
	}
	if got := ResolvePathRights(escape, ElementDocument, "/news//secret"); got != RightsAll {
		t.Fatalf("/news//secret does not match the /news/secret revoke prefix: %+v", got)
	}
}

func TestMatchingIsCaseSensitive(t *testing.T) {
	workspaces := []WorkspaceGrant{
		testGrant(1, ElementDocument, "/news", RightsAll),
	}
	if got := ResolvePathRights(workspaces, ElementDocument, "/NEWS"); got != RightsNone {
		t.Fatalf("/NEWS must not match /news: %+v", got)
	}
	if got := ResolvePathRights(workspaces, ElementDocument, "/news"); got != RightsAll {
		t.Fatalf("/news must match /news: %+v", got)
	}
}

func TestHasAnyPermission(t *testing.T) {
	access := UserAccess{GlobalPermissions: map[string]bool{"ai.images": true}}
	if !access.HasAnyPermission(nil) || !access.HasAnyPermission([]string{"ai.code", "ai.images"}) {
		t.Fatal("HasAnyPermission denied a held permission")
	}
	if access.HasAnyPermission([]string{"ai.code"}) {
		t.Fatal("HasAnyPermission granted a missing permission")
	}
	if !(UserAccess{IsAdmin: true}).HasAnyPermission([]string{"ai.code"}) {
		t.Fatal("admin must pass")
	}
}
