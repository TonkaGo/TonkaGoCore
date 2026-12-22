package store_test

import (
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestJobLocksAreIndependentAndReusable(t *testing.T) {
	db := dbtest.New(t)
	leader := store.AcquireCronLeader(db.Ctx, db.Pool)
	defer leader.Release()
	follower := store.AcquireCronLeader(db.Ctx, db.Pool)
	defer follower.Release()
	if !leader.Probe(db.Ctx) || follower.Probe(db.Ctx) {
		t.Fatal("expected exactly one scheduler leader")
	}
	unlock, err := store.TryVersionCleanupLock(db.Ctx, db.Pool)
	if err != nil || unlock == nil {
		t.Fatalf("cleanup should be independent of scheduler leadership: %v", err)
	}
	other, err := store.TryVersionCleanupLock(db.Ctx, db.Pool)
	unlock()
	if other != nil {
		other()
		t.Fatal("two concurrent cleanup owners")
	}
	if err != nil {
		t.Fatal(err)
	}
	leader.Release()
	if !follower.Probe(db.Ctx) {
		t.Fatal("follower did not take over")
	}
	again, err := store.TryVersionCleanupLock(db.Ctx, db.Pool)
	if err != nil || again == nil {
		t.Fatalf("cleanup did not release its lock: %v", err)
	}
	again()
}
