package service_test

import (
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func TestRecycleBinCleanupExpired(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	bin := service.NewRecycleBinService(store.NewRecycleBin(f.db.Queries()), nil)

	insert := func(path string, ageDays int) {
		t.Helper()
		if _, err := f.db.Pool.Exec(ctx, `INSERT INTO recycle_bin (element_kind, element_id, path, key_name, element_type, payload, deleted_by, deleted_at) VALUES ('object', 0, $1, 'x', 'object', '{}', $2, now() - make_interval(days => $3))`, path, f.userID, ageDays); err != nil {
			t.Fatal(err)
		}
	}
	insert("/old-thing", 40)
	insert("/fresh-thing", 1)

	cutoff := time.Now().AddDate(0, 0, -30)
	count, err := bin.CleanupExpired(ctx, cutoff, true)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("dry-run count = %d, want 1", count)
	}
	if entries, err := bin.List(ctx, adminAccess()); err != nil || len(entries) != 2 {
		t.Fatalf("dry run must not delete: entries=%v err=%v", entries, err)
	}

	count, err = bin.CleanupExpired(ctx, cutoff, false)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("purge count = %d, want 1", count)
	}
	entries, err := bin.List(ctx, adminAccess())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Path != "/fresh-thing" {
		t.Fatalf("remaining entries = %+v, want only the fresh one", entries)
	}
}
