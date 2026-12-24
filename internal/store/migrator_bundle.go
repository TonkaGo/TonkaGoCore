package store

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"
)

// bundleTableKey keeps bundle keys to safe identifier characters.
var bundleTableKey = regexp.MustCompile(`[^a-z0-9_]+`)

// BundleRegistryTable is the goose version table of one bundle.
func BundleRegistryTable(bundleKey string) (string, error) {
	key := strings.Trim(bundleTableKey.ReplaceAllString(strings.ToLower(bundleKey), "_"), "_")
	if key == "" {
		return "", fmt.Errorf("bundle migrations: invalid bundle key %q", bundleKey)
	}
	return "goose_bundle_" + key, nil
}

// MigrateBundle applies the migrations of one bundle with its own goose
// version table (goose_bundle_<key>): bundle versions can no longer
// collide with core versions or other bundles (before, a bundle file
// 0003_x.sql was silently skipped because the core had version 3).
//
// Adoption: bundles used to record their versions in the shared core
// table. When the bundle table does not exist yet, every version of
// this bundle's FS already applied in goose_db_version is copied over
// first, so existing installations do not re-run old migrations.
func MigrateBundle(ctx context.Context, databaseURL, bundleKey string, fsys fs.FS) error {
	table, err := BundleRegistryTable(bundleKey)
	if err != nil {
		return err
	}
	sqlDB, err := openSQLDB(databaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = sqlDB.Close() }()

	versionStore, err := database.NewStore(database.DialectPostgres, table)
	if err != nil {
		return fmt.Errorf("bundle migrations (%s): %w", bundleKey, err)
	}
	provider, err := migrationProvider(goose.DialectCustom, sqlDB, fsys,
		goose.WithStore(versionStore))
	if err != nil {
		return fmt.Errorf("bundle migrations (%s): %w", bundleKey, err)
	}
	versions := make([]int64, 0)
	for _, source := range provider.ListSources() {
		versions = append(versions, source.Version)
	}
	if err := adoptBundleHistory(ctx, sqlDB, table, versions); err != nil {
		return fmt.Errorf("bundle migrations (%s): adopt history: %w", bundleKey, err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("bundle migrations (%s): %w", bundleKey, err)
	}
	return nil
}

func adoptBundleHistory(ctx context.Context, sqlDB *sql.DB, table string, versions []int64) error {
	if len(versions) == 0 {
		return nil
	}
	exists, err := tableExists(ctx, sqlDB, table)
	if err != nil || exists {
		return err
	}
	coreExists, err := tableExists(ctx, sqlDB, gooseRegistryTable)
	if err != nil || !coreExists {
		return err
	}
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", transferLockKey); err != nil {
		return err
	}
	// Re-check under the lock (a concurrent start may have adopted).
	var already bool
	if err := tx.QueryRowContext(ctx, "SELECT to_regclass($1) IS NOT NULL", table).Scan(&already); err != nil || already {
		return err
	}
	rows, err := tx.QueryContext(ctx,
		"SELECT DISTINCT version_id FROM "+gooseRegistryTable+" WHERE is_applied AND version_id = ANY($1) ORDER BY version_id",
		versions)
	if err != nil {
		return err
	}
	var applied []int64
	for rows.Next() {
		var version int64
		if err := rows.Scan(&version); err != nil {
			_ = rows.Close() //nolint:sqlclosecheck // closed before the next statement of the transaction
			return err
		}
		applied = append(applied, version)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(applied) == 0 {
		return nil // fresh bundle: goose creates its table itself
	}
	ddl := strings.Replace(gooseRegistryDDL, "CREATE TABLE "+gooseRegistryTable, "CREATE TABLE "+table, 1)
	if _, err := tx.ExecContext(ctx, ddl); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO "+table+" (version_id, is_applied) VALUES (0, true)"); err != nil {
		return err
	}
	for _, version := range applied {
		if _, err := tx.ExecContext(ctx, "INSERT INTO "+table+" (version_id, is_applied) VALUES ($1, true)", version); err != nil {
			return err
		}
	}
	return tx.Commit()
}
