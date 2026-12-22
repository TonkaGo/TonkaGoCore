package service

import (
	"context"
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

type dominanceUsers struct {
	UserAdminStore
	users map[int64]core.User
	reset []int64
}

func (d *dominanceUsers) FindByID(_ context.Context, id int64) (*core.User, error) {
	user, ok := d.users[id]
	if !ok {
		return nil, nil
	}
	return &user, nil
}

func (d *dominanceUsers) UpdatePassword(_ context.Context, id int64, _ string) error {
	d.reset = append(d.reset, id)
	return nil
}

func (d *dominanceUsers) Update(_ context.Context, id int64, email, displayName, language string, active bool) (core.User, error) {
	user := d.users[id]
	user.Email = email
	return user, nil
}

type dominanceAccess map[int64]core.UserAccess

func (d dominanceAccess) Load(_ context.Context, id int64) (core.UserAccess, error) {
	return d[id], nil
}

// A users.manage holder must not take over an account that holds
// rights the caller lacks (password reset or email change).
func TestUserAdminRequiresDominance(t *testing.T) {
	users := &dominanceUsers{users: map[int64]core.User{
		2: {ID: 2, Username: "editor", Email: "editor@example.com"},
		3: {ID: 3, Username: "plain", Email: "plain@example.com"},
	}}
	access := dominanceAccess{
		2: {GlobalPermissions: map[string]bool{"settings.manage": true}},
		3: {},
	}
	service := NewUserService(users, access)
	caller := core.UserAccess{UserID: 1, GlobalPermissions: map[string]bool{PermissionUsersManage: true}}
	password := "Korrekt-Pferd-42-Batterie!"

	if err := service.ResetPassword(t.Context(), caller, 2, password); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("reset of a stronger account: %v, want forbidden", err)
	}
	if _, err := service.Update(t.Context(), caller, 2, "attacker@example.com", "Editor", "de", true); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("email change of a stronger account: %v, want forbidden", err)
	}
	if _, err := service.Update(t.Context(), caller, 2, "editor@example.com", "Neuer Name", "de", true); err != nil {
		t.Fatalf("profile change without email change: %v", err)
	}
	if err := service.ResetPassword(t.Context(), caller, 3, password); err != nil {
		t.Fatalf("reset of a weaker account: %v", err)
	}
	if err := NewUserService(users).ResetPassword(t.Context(), caller, 3, password); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("without access store: %v, want forbidden (fail closed)", err)
	}
	if err := service.ResetPassword(t.Context(), core.UserAccess{IsAdmin: true}, 2, password); err != nil {
		t.Fatalf("admin reset: %v", err)
	}
}
