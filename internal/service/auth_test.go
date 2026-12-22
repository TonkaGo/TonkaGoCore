package service_test

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func newAuthService(t *testing.T) (service.AuthService, *dbtest.DB) {
	t.Helper()
	db := dbtest.New(t)
	return *service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries())), db
}

func TestLoginSucceedsAndRecordsLogin(t *testing.T) {
	auth, db := newAuthService(t)

	user, err := auth.CreateUser(db.Ctx, "alice", "alice@example.com", "Korrekt-Pferd-42-Batterie!", "Alice", false)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if user.Language != "en" {
		t.Fatalf("new user language = %q, want en", user.Language)
	}

	loggedIn, err := auth.Login(db.Ctx, "alice", "Korrekt-Pferd-42-Batterie!")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if loggedIn.ID != user.ID {
		t.Fatalf("logged in id = %d, want %d", loggedIn.ID, user.ID)
	}

	refreshed, err := auth.FindUser(db.Ctx, user.ID)
	if err != nil {
		t.Fatalf("find user: %v", err)
	}
	if refreshed == nil || refreshed.LastLoginAt == nil {
		t.Fatal("last_login_at must be recorded")
	}
}

func TestWrongPasswordIsRejected(t *testing.T) {
	auth, db := newAuthService(t)

	if _, err := auth.CreateUser(db.Ctx, "bob", "bob@example.com", "Korrekt-Pferd-42-Batterie!", "Bob", false); err != nil {
		t.Fatalf("create user: %v", err)
	}

	if _, err := auth.Login(db.Ctx, "bob", "wrong-password"); !errors.Is(err, service.ErrInvalidCredentials) {
		t.Fatalf("wrong password = %v, want ErrInvalidCredentials", err)
	}
	if _, err := auth.Login(db.Ctx, "nobody", "whatever"); !errors.Is(err, service.ErrInvalidCredentials) {
		t.Fatalf("unknown user = %v, want ErrInvalidCredentials", err)
	}
}

func TestInactiveUserCannotLogIn(t *testing.T) {
	auth, db := newAuthService(t)

	user, err := auth.CreateUser(db.Ctx, "carol", "carol@example.com", "Korrekt-Pferd-42-Batterie!", "Carol", false)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if _, err := db.Pool.Exec(db.Ctx,
		"UPDATE users SET active = FALSE WHERE id = $1", user.ID); err != nil {
		t.Fatalf("update: %v", err)
	}

	if _, err := auth.Login(db.Ctx, "carol", "Korrekt-Pferd-42-Batterie!"); !errors.Is(err, service.ErrInactiveUser) {
		t.Fatalf("inactive login = %v, want ErrInactiveUser", err)
	}
}

func TestResetPasswordChangesCredentials(t *testing.T) {
	auth, db := newAuthService(t)

	if _, err := auth.CreateUser(db.Ctx, "dave", "dave@example.com", "Altes-Pferd-11-Sicher!", "Dave", false); err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := auth.ResetPassword(db.Ctx, "dave", "Neues-Pferd-22-Sicher!"); err != nil {
		t.Fatalf("reset password: %v", err)
	}

	if _, err := auth.Login(db.Ctx, "dave", "Neues-Pferd-22-Sicher!"); err != nil {
		t.Fatalf("login with new password: %v", err)
	}
	if _, err := auth.Login(db.Ctx, "dave", "Altes-Pferd-11-Sicher!"); !errors.Is(err, service.ErrInvalidCredentials) {
		t.Fatalf("old password = %v, want ErrInvalidCredentials", err)
	}
}

func TestResetPasswordOfUnknownUserIsNotFound(t *testing.T) {
	auth, db := newAuthService(t)

	if err := auth.ResetPassword(db.Ctx, "nobody", "Korrekt-Pferd-42-Batterie!"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("reset unknown = %v, want core.ErrNotFound", err)
	}
}
