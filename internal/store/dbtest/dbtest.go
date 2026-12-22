// Package dbtest provides throwaway migrated databases for repository and
// service tests. Tests skip when TEST_DATABASE_URL is not set; use
// scripts/test-db.sh or the CI postgres service.
package dbtest

import (
	"context"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// testCounter makes database names unique across tests in one run.
var testCounter int

// DB is a fresh, migrated test database.
type DB struct {
	Pool *pgxpool.Pool
	Ctx  context.Context
	URL  string
}

// Queries returns the sqlc query set bound to the test pool.
func (d *DB) Queries() *sqlc.Queries {
	return sqlc.New(d.Pool)
}

// MigrationsFS points at the repository migrations directory; it is
// located by walking up from this file so the depth of the calling test
// package does not matter.
func MigrationsFS() fs.FS {
	if _, thisFile, _, ok := runtime.Caller(0); ok {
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
	}
	return os.DirFS("../../migrations")
}

// New creates a fresh database from TEST_DATABASE_URL, migrates it and
// drops it after the test. Set TONKAGO_KEEP_TEST_DB to keep the database
// for debugging.
func New(t *testing.T) *DB {
	t.Helper()
	baseURL := os.Getenv("TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()

	testCounter++
	adminConfig, err := pgxpool.ParseConfig(baseURL)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	// The admin pool only creates/drops databases; one connection
	// keeps parallel test packages well below server limits.
	adminConfig.MaxConns = 1
	databaseName := fmt.Sprintf("tonkago_test_%d_%d", time.Now().UnixNano(), testCounter)

	adminPool, err := pgxpool.NewWithConfig(ctx, adminConfig)
	if err != nil {
		t.Fatalf("connect admin database: %v", err)
	}
	if _, err := adminPool.Exec(ctx,
		"CREATE DATABASE "+databaseName); err != nil {
		adminPool.Close()
		t.Fatalf("create test database: %v", err)
	}

	databaseURL, err := swapDatabaseName(baseURL, databaseName)
	if err != nil {
		t.Fatalf("build test database url: %v", err)
	}

	pool, err := store.Connect(ctx, databaseURL, 4)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
		if os.Getenv("TONKAGO_KEEP_TEST_DB") != "" {
			t.Logf("keeping test database %s", databaseName)
			return
		}
		adminPool, adminErr := pgxpool.New(ctx, baseURL)
		if adminErr != nil {
			return
		}
		defer adminPool.Close()
		_, _ = adminPool.Exec(ctx,
			"DROP DATABASE "+databaseName+" WITH (FORCE)")
	})

	if err := store.Migrate(ctx, databaseURL, MigrationsFS()); err != nil {
		pool.Close()
		t.Fatalf("migrate test database: %v", err)
	}
	return &DB{Pool: pool, Ctx: ctx, URL: databaseURL}
}

func swapDatabaseName(databaseURL, databaseName string) (string, error) {
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		return "", err
	}
	parsed.Path = "/" + databaseName
	return parsed.String(), nil
}
