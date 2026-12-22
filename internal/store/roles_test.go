package store_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestRoleSaveIsAtomic(t *testing.T) {
	db := dbtest.New(t)
	roles := store.NewRoles(db.Pool, db.Queries())
	news := core.WorkspaceGrant{ElementType: core.ElementDocument, PathPrefix: "/news", Rights: core.PathRights{View: true}}

	saved, err := roles.Save(db.Ctx, 0, store.RoleDefinition{
		Name: "Editors", Permissions: []string{"assets.upload", "events.view"}, Workspaces: []core.WorkspaceGrant{news},
	})
	if err != nil || len(saved.Added) != 2 || len(saved.Removed) != 0 {
		t.Fatalf("create = %+v, %v", saved, err)
	}
	id := saved.Role.ID

	// The second grant violates the unique constraint after the name,
	// the permissions and the first grant were already written.
	broken := store.RoleDefinition{Name: "Renamed", Permissions: []string{"users.manage"}, Workspaces: []core.WorkspaceGrant{news, news}}
	if _, err := roles.Save(db.Ctx, id, broken); err == nil {
		t.Fatal("duplicate workspace grant accepted")
	}
	role, err := roles.Get(db.Ctx, id)
	if err != nil || role == nil || role.Name != "Editors" {
		t.Fatalf("role after failed update = %+v, %v", role, err)
	}
	permissions, err := roles.Permissions(db.Ctx, id)
	if err != nil || !slices.Equal(permissions, []string{"assets.upload", "events.view"}) {
		t.Fatalf("permissions after failed update = %v, %v", permissions, err)
	}
	if grants, err := roles.Workspaces(db.Ctx, id); err != nil || len(grants) != 1 {
		t.Fatalf("grants after failed update = %v, %v", grants, err)
	}
	if _, err := roles.Save(db.Ctx, 0, broken); err == nil {
		t.Fatal("broken role created")
	}
	if all, err := roles.List(db.Ctx); err != nil || len(all) != 1 {
		t.Fatalf("roles after failed create = %v, %v", all, err)
	}

	saved, err = roles.Save(db.Ctx, id, store.RoleDefinition{Name: "Editors", Permissions: []string{"events.view", "users.manage"}})
	if err != nil || !slices.Equal(saved.Added, []string{"users.manage"}) || !slices.Equal(saved.Removed, []string{"assets.upload"}) {
		t.Fatalf("update = %+v, %v", saved, err)
	}
	if _, err := roles.Save(db.Ctx, id+999, store.RoleDefinition{Name: "Missing"}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("unknown role = %v", err)
	}
}
