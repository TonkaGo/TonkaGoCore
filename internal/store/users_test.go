package store_test

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func testUser(username string) core.NewUser {
	return core.NewUser{
		Username:     username,
		Email:        username + "@example.com",
		PasswordHash: "argon2-placeholder",
		DisplayName:  "Alice",
		IsAdmin:      false,
	}
}

func TestCreatesAndFindsAUser(t *testing.T) {
	db := dbtest.New(t)
	repo := store.NewUsers(db.Queries())

	created, err := repo.Create(db.Ctx, testUser("alice"))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Username != "alice" {
		t.Fatalf("username = %q", created.Username)
	}
	if created.IsAdmin {
		t.Fatal("is_admin must default to false")
	}

	found, err := repo.FindByUsername(db.Ctx, "alice")
	if err != nil {
		t.Fatalf("find by username: %v", err)
	}
	if found == nil || found.ID != created.ID {
		t.Fatalf("found = %+v", found)
	}

	byID, err := repo.FindByID(db.Ctx, created.ID)
	if err != nil {
		t.Fatalf("find by id: %v", err)
	}
	if byID == nil || byID.Email != "alice@example.com" {
		t.Fatalf("byID = %+v", byID)
	}
}

func TestDuplicateUsernameIsAConflict(t *testing.T) {
	db := dbtest.New(t)
	repo := store.NewUsers(db.Queries())

	if _, err := repo.Create(db.Ctx, testUser("alice")); err != nil {
		t.Fatalf("create: %v", err)
	}

	duplicate := testUser("alice")
	duplicate.Email = "other@example.com"
	_, err := repo.Create(db.Ctx, duplicate)
	var conflict *store.ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("duplicate must be a conflict, got %v", err)
	}
}

func TestUpdatesPasswordAndRecordsLogin(t *testing.T) {
	db := dbtest.New(t)
	repo := store.NewUsers(db.Queries())

	created, err := repo.Create(db.Ctx, testUser("alice"))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := repo.UpdatePassword(db.Ctx, created.ID, "new-hash"); err != nil {
		t.Fatalf("update password: %v", err)
	}
	if err := repo.RecordLogin(db.Ctx, created.ID); err != nil {
		t.Fatalf("record login: %v", err)
	}

	stored, err := repo.FindByID(db.Ctx, created.ID)
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if stored == nil {
		t.Fatal("user must exist")
	}
	if stored.PasswordHash != "new-hash" {
		t.Fatalf("password_hash = %q", stored.PasswordHash)
	}
	if stored.LastLoginAt == nil {
		t.Fatal("last_login_at must be set")
	}
}

func TestMissingUserIsNotFound(t *testing.T) {
	db := dbtest.New(t)
	repo := store.NewUsers(db.Queries())

	found, err := repo.FindByID(db.Ctx, 999)
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if found != nil {
		t.Fatal("unknown user must return nil")
	}
	if err := repo.UpdatePassword(db.Ctx, 999, "hash"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("update password = %v, want core.ErrNotFound", err)
	}
}
