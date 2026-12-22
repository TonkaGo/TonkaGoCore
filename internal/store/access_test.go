package store_test

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func createAccessTestUser(db *dbtest.DB) (int64, error) {
	created, err := store.NewUsers(db.Queries()).Create(db.Ctx, core.NewUser{
		Username:     "editor",
		Email:        "editor@example.com",
		PasswordHash: "hash",
		DisplayName:  "Editor",
		IsAdmin:      false,
	})
	if err != nil {
		return 0, err
	}
	return created.ID, nil
}

func TestCombinesPermissionsAndWorkspaces(t *testing.T) {
	db := dbtest.New(t)

	userID, err := createAccessTestUser(db)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	var roleID int64
	if err := db.Pool.QueryRow(db.Ctx,
		"INSERT INTO roles (name) VALUES ('editors') RETURNING id",
	).Scan(&roleID); err != nil {
		t.Fatalf("create role: %v", err)
	}
	if _, err := db.Pool.Exec(db.Ctx,
		"INSERT INTO user_roles (user_id, role_id) VALUES ($1, $2)", userID, roleID,
	); err != nil {
		t.Fatalf("link role: %v", err)
	}
	if _, err := db.Pool.Exec(db.Ctx,
		"INSERT INTO role_permissions (role_id, permission) VALUES ($1, 'assets.upload')", roleID,
	); err != nil {
		t.Fatalf("add permission: %v", err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `
		INSERT INTO role_workspaces (role_id, element_type, path_prefix, can_list, can_view)
		VALUES ($1, 'document', '/news', TRUE, TRUE)`, roleID,
	); err != nil {
		t.Fatalf("add workspace: %v", err)
	}

	access, err := store.NewAccess(db.Queries()).Load(db.Ctx, userID)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if access.IsAdmin {
		t.Fatal("editor must not be an admin")
	}
	if !access.HasPermission("assets.upload") {
		t.Fatal("assets.upload must be granted")
	}
	if access.HasPermission("users.manage") {
		t.Fatal("users.manage must stay denied")
	}
	if !access.Allows(core.ElementDocument, "/news/2026", core.RightView) {
		t.Fatal("view on /news/2026 must be allowed")
	}
	if !access.Allows(core.ElementDocument, "/news", core.RightList) {
		t.Fatal("list on /news must be allowed")
	}
	if access.Allows(core.ElementDocument, "/shop", core.RightView) {
		t.Fatal("view on /shop must be denied")
	}
	if access.Allows(core.ElementAsset, "/news", core.RightView) {
		t.Fatal("document grant must not apply to assets")
	}
}

func TestAdminFlagIsLoaded(t *testing.T) {
	db := dbtest.New(t)

	created, err := store.NewUsers(db.Queries()).Create(db.Ctx, core.NewUser{
		Username:     "root",
		Email:        "root@example.com",
		PasswordHash: "hash",
		DisplayName:  "Root",
		IsAdmin:      true,
	})
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}

	access, err := store.NewAccess(db.Queries()).Load(db.Ctx, created.ID)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !access.IsAdmin {
		t.Fatal("is_admin must be loaded")
	}
	if !access.Allows(core.ElementDocument, "/anything", core.RightDelete) {
		t.Fatal("admin must be allowed to delete")
	}
}

func TestUnknownUserIsNotFound(t *testing.T) {
	db := dbtest.New(t)

	_, err := store.NewAccess(db.Queries()).Load(db.Ctx, 999)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("load = %v, want core.ErrNotFound", err)
	}
}
