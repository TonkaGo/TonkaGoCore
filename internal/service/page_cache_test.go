package service_test

import (
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func TestPageCacheInFlight(t *testing.T) {
	db, _ := newFormFixtures(t)
	ctx := store.ObservePage(db.Ctx, 1, 2)
	store.PageDependsOn(ctx, "assets", 7)
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, "SELECT touch_page_cache('assets:7')"); err != nil {
		t.Fatal(err)
	}
	before := store.PageSnapshot(ctx, db.Pool)
	keys := store.PageScopes(ctx)
	if !store.PageCurrent(ctx, db.Pool, before, keys) {
		t.Fatal("uncommitted change")
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if store.PageCurrent(ctx, db.Pool, before, keys) {
		t.Fatal("stale in-flight render")
	}
	fresh := store.PageSnapshot(ctx, db.Pool)
	if _, err = db.Pool.Exec(ctx, "SELECT touch_page_cache('assets:8')"); err != nil {
		t.Fatal(err)
	}
	if !store.PageCurrent(ctx, db.Pool, fresh, keys) {
		t.Fatal("unrelated asset")
	}
	if err = bundle.InvalidatePage(ctx, db.Pool, 2); err != nil {
		t.Fatal(err)
	}
	if store.PageCurrent(ctx, db.Pool, fresh, keys) {
		t.Fatal("explicit page invalidation")
	}
}
