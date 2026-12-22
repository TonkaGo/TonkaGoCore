package service

import (
	"context"
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestResetSecondFactor(t *testing.T) {
	ctx := context.Background()
	store := &fakeSecurityStore{twoFA: map[int64]bool{2: true}}
	store.passkeys = []core.Passkey{
		{ID: []byte("a"), UserID: 2}, {ID: []byte("b"), UserID: 2}, {ID: []byte("c"), UserID: 3},
	}
	users := &fakeUserLookup{users: map[int64]core.User{
		1: {ID: 1, Username: "admin", IsAdmin: true, Active: true},
		2: {ID: 2, Username: "hans", Email: "hans@example.com", Active: true, TwoFAEmailEnabled: true},
	}}
	svc := NewSecurityService(store, users)
	admin := core.UserAccess{UserID: 1, IsAdmin: true}

	status, err := svc.SecondFactorStatusOf(ctx, admin, 2)
	if err != nil || !status.Enabled || !status.EmailCode || status.Passkeys != 2 {
		t.Fatalf("status: %+v %v", status, err)
	}
	if _, err := svc.SecondFactorStatusOf(ctx, core.UserAccess{UserID: 2}, 2); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("non-admin status: %v", err)
	}
	if _, err := svc.ResetSecondFactor(ctx, core.UserAccess{UserID: 5, GlobalPermissions: map[string]bool{PermissionUsersManage: true}}, 2); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("non-admin reset: %v", err)
	}
	var validation *ValidationError
	if _, err := svc.ResetSecondFactor(ctx, admin, 1); !errors.As(err, &validation) {
		t.Fatalf("own account: %v", err)
	}
	if _, err := svc.ResetSecondFactor(ctx, admin, 99); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("unknown user: %v", err)
	}

	result, err := svc.ResetSecondFactor(ctx, admin, 2)
	if err != nil || !result.EmailCode || result.Passkeys != 2 {
		t.Fatalf("reset: %+v %v", result, err)
	}
	if store.twoFA[2] {
		t.Fatal("email code still enabled")
	}
	if left, _ := store.ListPasskeys(ctx, 2); len(left) != 0 {
		t.Fatalf("passkeys left: %d", len(left))
	}
	if other, _ := store.ListPasskeys(ctx, 3); len(other) != 1 {
		t.Fatal("passkeys of other users must stay")
	}
}
