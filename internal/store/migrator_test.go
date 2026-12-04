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
	if applied != 14 {
		t.Fatalf("applied migrations = %d, want 14", applied)
	}
	for _, table := range []string{
		"users", "roles", "user_roles", "role_permissions", "role_workspaces",
		"tower_sessions.session", "object_classes", "objects", "relations",
		"sessions", "versions", "version_drafts",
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

func TestSQLxHistoryIsImported(t *testing.T) {
	db := dbtest.New(t)

	// Rebuild the real legacy scenario: a database with only the sqlx
	// history table, no goose registry yet.
	if _, err := db.Pool.Exec(db.Ctx, "DROP TABLE goose_db_version"); err != nil {
		t.Fatalf("drop goose registry: %v", err)
	}
	if _, err := db.Pool.Exec(db.Ctx, `
		CREATE TABLE _sqlx_migrations (
			version BIGINT PRIMARY KEY,
			description TEXT NOT NULL,
			installed_on TIMESTAMPTZ NOT NULL DEFAULT now(),
			success BOOLEAN NOT NULL,
			checksum BYTEA,
			execution_time BIGINT NOT NULL
		)`); err != nil {
		t.Fatalf("create legacy table: %v", err)
	}
	// All fourteen migrations were successful under sqlx; after the transfer
	// the goose registry must reflect the same history and apply nothing.
	for _, version := range []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14} {
		if _, err := db.Pool.Exec(db.Ctx,
			"INSERT INTO _sqlx_migrations (version, description, success, execution_time) VALUES ($1, $2, true, 0)",
			version, "legacy",
		); err != nil {
			t.Fatalf("insert legacy row: %v", err)
		}
	}

	if err := store.Migrate(db.Ctx, db.URL, dbtest.MigrationsFS()); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var applied int
	if err := db.Pool.QueryRow(db.Ctx,
		"SELECT count(*) FROM goose_db_version WHERE is_applied AND version_id > 0",
	).Scan(&applied); err != nil {
		t.Fatalf("read goose registry: %v", err)
	}
	if applied != 14 {
		t.Fatalf("applied migrations = %d, want 14 (imported from legacy table)", applied)
	}

	var legacyExists bool
	if err := db.Pool.QueryRow(db.Ctx,
		"SELECT to_regclass('_sqlx_migrations') IS NOT NULL",
	).Scan(&legacyExists); err != nil {
		t.Fatalf("check legacy table: %v", err)
	}
	if legacyExists {
		t.Fatal("legacy table must be dropped after the transfer")
	}
}
