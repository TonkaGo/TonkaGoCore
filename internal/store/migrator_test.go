package store_test

import (
	"testing"

	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func TestMigrationsAreApplied(t *testing.T) {
	db := dbtest.New(t)

	var applied int
	if err := db.Pool.QueryRow(db.Ctx,
		"SELECT count(*) FROM goose_db_version WHERE is_applied AND version_id > 0",
	).Scan(&applied); err != nil {
		t.Fatalf("read goose registry: %v", err)
	}
	if applied != 24 {
		t.Fatalf("applied migrations = %d, want 24", applied)
	}
	for _, table := range []string{
		"users", "roles", "user_roles", "role_permissions", "role_workspaces",
		"tower_sessions.session", "object_classes", "objects", "relations",
		"sessions", "versions", "version_drafts",
		"notifications", "element_workflow_states", "redirects", "login_attempts",
		"element_schedules", "element_locks",
	} {
		var exists bool
		if err := db.Pool.QueryRow(db.Ctx,
			"SELECT to_regclass($1) IS NOT NULL", table,
		).Scan(&exists); err != nil {
			t.Fatalf("check table %s: %v", table, err)
		}
		if !exists {
			t.Fatalf("table %s is missing", table)
		}
	}
}

func TestRunningMigrationsAgainIsIdempotent(t *testing.T) {
	db := dbtest.New(t)

	var before, after int
	if err := db.Pool.QueryRow(db.Ctx,
		"SELECT count(*) FROM goose_db_version WHERE is_applied AND version_id > 0",
	).Scan(&before); err != nil {
		t.Fatalf("read goose registry: %v", err)
	}
	if err := store.Migrate(db.Ctx, db.URL, dbtest.MigrationsFS()); err != nil {
		t.Fatalf("migrate again: %v", err)
	}
	if err := db.Pool.QueryRow(db.Ctx,
		"SELECT count(*) FROM goose_db_version WHERE is_applied AND version_id > 0",
	).Scan(&after); err != nil {
		t.Fatalf("read goose registry: %v", err)
	}
	if before != after {
		t.Fatalf("idempotent run changed history: %d -> %d", before, after)
	}
}
