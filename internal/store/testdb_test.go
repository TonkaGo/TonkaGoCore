package store

import (
	"context"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/patina-cms/patina/internal/store/sqlc"
)

// testCounter makes database names unique across tests in one run.
var testCounter int

type testDB struct {
	Pool *pgxpool.Pool
	Ctx  context.Context
	URL  string
}

// migrationsFS points at the repository migrations directory relative to
// the package directory.
func migrationsFS() fs.FS {
	return os.DirFS("../../migrations")
}

// newTestDB creates a fresh database from TEST_DATABASE_URL, migrates it
// with the embedded migrations and returns a pool to it. Tests skip when
// TEST_DATABASE_URL is not set (scripts/test-db.sh or the CI service).
func newTestDB(t *testing.T) *testDB {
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
	databaseName := fmt.Sprintf("patina_test_%d_%d", time.Now().UnixNano(), testCounter)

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

	pool, err := Connect(ctx, databaseURL, 4)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
		if os.Getenv("PATINA_KEEP_TEST_DB") != "" {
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

	if err := Migrate(ctx, databaseURL, migrationsFS()); err != nil {
		pool.Close()
		t.Fatalf("migrate test database: %v", err)
	}
	return &testDB{Pool: pool, Ctx: ctx, URL: databaseURL}
}

func newQueries(pool *pgxpool.Pool) *sqlc.Queries {
	return sqlc.New(pool)
}

func swapDatabaseName(databaseURL, databaseName string) (string, error) {
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		return "", err
	}
	parsed.Path = "/" + databaseName
	return parsed.String(), nil
}
