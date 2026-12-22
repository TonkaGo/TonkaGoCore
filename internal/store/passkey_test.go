package store_test

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestPasskeyEligibilityAndCounterAreUpdatedAtomically(t *testing.T) {
	db := dbtest.New(t)
	user, err := store.NewUsers(db.Queries()).Create(db.Ctx, testUser("editor"))
	if err != nil {
		t.Fatal(err)
	}
	repo := store.NewSecurity(db.Queries())
	key, err := repo.CreatePasskey(db.Ctx, core.Passkey{ID: []byte{1}, UserID: user.ID, PublicKey: []byte{2}, Transports: []string{"internal"}})
	if err != nil {
		t.Fatal(err)
	}
	if key.BackupEligible != nil {
		t.Fatal("legacy passkey should have unknown eligibility")
	}
	for _, counter := range []uint64{0, 0, 1} {
		if err := repo.UpdatePasskeyUse(db.Ctx, key.ID, counter, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.UpdatePasskeyUse(db.Ctx, key.ID, 2, false); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("flag change: %v", err)
	}
	if err := repo.UpdatePasskeyUse(db.Ctx, key.ID, 1, true); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("repeated nonzero counter: %v", err)
	}
	got, err := repo.FindPasskey(db.Ctx, key.ID)
	if err != nil || got == nil || got.BackupEligible == nil || !*got.BackupEligible || got.SignCount != 1 || got.LastUsedAt == nil {
		t.Fatalf("unexpected credential state after conflict: %v", err)
	}
}
