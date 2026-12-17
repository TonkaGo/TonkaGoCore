package store_test

// The sqlx → goose history import: a database migrated to the legacy
// frontier with the goose registry lost but the sqlx history table
// present must import the full history. The consolidated schema file
// (0001_init) sits below the frontier, so an already-migrated database
// has no pending files left; older releases with the historical file
// set applied everything above the frontier instead.

import (
	"context"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tonkago/tonkago/internal/store"
)

// migrationsFS locates the repository migrations directory (same walk
// as dbtest.MigrationsFS).
func migrationsFS(t *testing.T) fs.FS {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatalf("cannot locate migrations")
	}
	dir := filepath.Dir(thisFile)
	for range 6 {
		candidate := filepath.Join(dir, "migrations")
		if entries, err := os.ReadDir(candidate); err == nil {
			for _, entry := range entries {
				if filepath.Ext(entry.Name()) == ".sql" {
					return os.DirFS(candidate)
				}
			}
		}
		dir = filepath.Dir(dir)
	}
	t.Fatalf("migrations directory not found")
	return nil
}

// legacyFrontierFS copies the migrations up to 0014 into a temp
// directory (goose reads the whole FS; trimming by wrapper breaks its
// listing).
func legacyFrontierFS(t *testing.T) fs.FS {
	t.Helper()
	full := migrationsFS(t)
	dir := t.TempDir()
	entries, err := fs.ReadDir(full, ".")
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	for _, entry := range entries {
		if len(entry.Name()) >= 4 {
			if version, err := strconv.Atoi(entry.Name()[0:4]); err == nil && version > 14 {
				continue
			}
		}
		content, err := fs.ReadFile(full, entry.Name())
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		if err := os.WriteFile(filepath.Join(dir, entry.Name()), content, 0o600); err != nil {
			t.Fatalf("write %s: %v", entry.Name(), err)
		}
	}
	return os.DirFS(dir)
}

func TestSQLxHistoryIsImported(t *testing.T) {
	baseURL := os.Getenv("TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	fullFS := migrationsFS(t)

	// Own database, NOT migrated: first apply only 1-14.
	adminPool, err := pgxpool.New(ctx, baseURL)
	if err != nil {
		t.Fatalf("connect admin: %v", err)
	}
	defer adminPool.Close()
	databaseName := "tonkago_test_legacy_" + strconv.FormatInt(time.Now().UnixNano(), 10)
	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+databaseName); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		_, _ = adminPool.Exec(ctx, "DROP DATABASE "+databaseName+" WITH (FORCE)")
	})
	parsed, err := url.Parse(baseURL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	parsed.Path = "/" + databaseName
	databaseURL := parsed.String()

	if err := store.Migrate(ctx, databaseURL, legacyFrontierFS(t)); err != nil {
		t.Fatalf("migrate legacy frontier: %v", err)
	}

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	// The legacy state: goose registry lost, sqlx history table with
	// all fourteen successful versions.
	if _, err := pool.Exec(ctx, "DROP TABLE goose_db_version"); err != nil {
		t.Fatalf("drop goose registry: %v", err)
	}
	if _, err := pool.Exec(ctx, `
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
	for _, version := range []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14} {
		if _, err := pool.Exec(ctx,
			"INSERT INTO _sqlx_migrations (version, description, success, execution_time) VALUES ($1, $2, true, 0)",
			version, "legacy",
		); err != nil {
			t.Fatalf("insert legacy row: %v", err)
		}
	}

	if _, err := pool.Exec(ctx, "INSERT INTO translations (key, language, text) VALUES ($1, $2, $3)", "legacy.label", "de", "Alt"); err != nil {
		t.Fatalf("seed legacy translation: %v", err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO users (username, email, password_hash, display_name, language) VALUES ($1, $2, $3, $4, $5)", "legacy", "legacy@example.test", "hash", "Legacy", "de"); err != nil {
		t.Fatalf("seed legacy user: %v", err)
	}

	// The upgrade: full FS → import 1-14, apply 15+.
	if err := store.Migrate(ctx, databaseURL, fullFS); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var applied int
	if err := pool.QueryRow(ctx,
		"SELECT count(*) FROM goose_db_version WHERE is_applied AND version_id > 0",
	).Scan(&applied); err != nil {
		t.Fatalf("read goose registry: %v", err)
	}
	// Imported history 1-14 plus the post-consolidation migrations
	// now in the FS (0047 rail_pinned, 0048 asset_sort_index, 0049
	// security_auth, 0050 select_options, 0051 select_options_meta,
	// 0052 quantity_values, 0053 video_thumbnails, 0054
	// video_renditions, 0055 schedule_version, 0056 schedule_actions,
	// 0057 video_default_config, 0058 newsletter_campaign_class,
	// 0059 user_open_tabs, 0060 video_rendition_attempts,
	// 0061 query_indexes, 0062 search_trgm_indexes,
	// 0063 classification_store, 0064 notification_reads,
	// 0065 class_icon, 0066 selectoption_source,
	// 0067 fieldcollection_group_icon, 0068 drop_classification_store).
	// 39 imported history entries plus the migrations added above the
	// consolidated frontier since (0072 redirects, 0073 website settings,
	// 0074 content references, 0075 website settings links, 0076 user grid prefs).
	if applied != 45 {
		t.Fatalf("applied migrations = %d, want 45 (imported history + migrations above the frontier; the consolidated file is below it)", applied)
	}
	var copies int
	if err := pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM translations WHERE key = $1 AND language = $2 AND text = $3 AND domain = 'messages') + (SELECT count(*) FROM studio_translations WHERE key = $1 AND language = $2 AND text = $3)", "legacy.label", "de", "Alt").Scan(&copies); err != nil || copies != 1 {
		t.Fatalf("legacy translation copies = %d, want 1 (messages only; no domain migrations in the consolidated set), %v", copies, err)
	}
	var language string
	if err := pool.QueryRow(ctx, "SELECT language FROM users WHERE username = $1", "legacy").Scan(&language); err != nil || language != "de" {
		t.Fatalf("legacy user language = %q, %v", language, err)
	}

	var legacyExists bool
	if err := pool.QueryRow(ctx,
		"SELECT to_regclass('_sqlx_migrations') IS NOT NULL",
	).Scan(&legacyExists); err != nil {
		t.Fatalf("check legacy table: %v", err)
	}
	if legacyExists {
		t.Fatal("legacy table must be dropped after the transfer")
	}
}
