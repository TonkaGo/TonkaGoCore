package bundleaccess

import (
	"context"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestZeroAccessGrantsNothing(t *testing.T) {
	var access Access
	if access.Valid() || access.IsAdmin() || access.IsSystem() || access.Has("ai.manage") {
		t.Fatal("zero access must grant nothing")
	}
	if Core(access).IsAdmin {
		t.Fatal("zero access must map to no core rights")
	}
}

func TestSystemAccessIsExplicit(t *testing.T) {
	access := System("import")
	if !access.IsSystem() || !access.IsAdmin() || access.UserID() != 0 || access.Reason() != "import" {
		t.Fatalf("unexpected system access: %+v", access)
	}
	if System("").Reason() == "" {
		t.Fatal("system access needs a logged reason")
	}
}

func TestUserAccessKeepsRights(t *testing.T) {
	access := FromUser(core.UserAccess{UserID: 7, GlobalPermissions: map[string]bool{"ai.manage": true}})
	if access.IsAdmin() || access.IsSystem() || access.UserID() != 7 || !access.Has("ai.manage") || access.Has("users.manage") {
		t.Fatalf("unexpected user access: %+v", access)
	}
}

func TestRequestContext(t *testing.T) {
	if _, ok := FromRequest(context.Background()); ok {
		t.Fatal("no access expected on a bare context")
	}
	ctx := WithRequest(context.Background(), FromUser(core.UserAccess{UserID: 3}))
	access, ok := FromRequest(ctx)
	if !ok || access.UserID() != 3 {
		t.Fatal("request access lost")
	}
	if _, ok := FromRequest(WithRequest(context.Background(), Access{})); ok {
		t.Fatal("an invalid access must not count as authenticated")
	}
}
