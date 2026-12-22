// Package migration pairs embedded version folders with compiled Go steps.
// The host runs SQL and Go checks in a single Goose transaction per version.
package migration

import (
	"context"
	"database/sql"
	"io/fs"
)

// Run must use tx for database writes. External operations must be idempotent.
type Run func(context.Context, *sql.Tx) error

// Steps contains optional callbacks keyed by the complete directory name.
type Steps struct {
	Migrate  Run
	Verify   Run
	Rollback Run
}

// Files can be returned from the existing bundle.MigrationProvider.Migrations method.
type Files struct {
	fs.FS
	Scripts map[string]Steps
}
