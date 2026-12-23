# Versioned updates

## Operations

Run `tonkago migrate status` and review the pending Core and bundle versions.
Use `bash scripts/update.sh --dry-run` in the Skeleton checkout before the
actual update. A fast-forward of your reviewed project branch updates sources.
The explicit update command builds the application and backs up database
and project data before applying migrations and installing missing labels.
Visitors see the [maintenance page](maintenance.md#during-updates) while the
application is stopped. Stop external writers before maintenance. Preserve secrets separately.

## Migration authoring

Keep historical flat Goose SQL files unchanged. New updates can be folders.
Core starts at `0081_initial`. Use `0089_description` for the next change.
Bundle versions are isolated by bundle key. Use a unique ascending number
and never edit a released migration. Migration folders may contain:

- `migration.json` with a non-empty description and `"script": true` for callbacks
- `up.sql` for PostgreSQL statements
- compiled Go functions for data changes, verification and rollback
- `down.sql` for a reversible schema change

Include `up.sql` or a Go data change. Use ordinary transaction-safe SQL with
no transaction control. Never include shell commands or psql directives.
SQL, Go migration, verification and the version write use a single transaction.
A failed version can be retried. Completed versions are skipped. PostgreSQL
session locks serialize Goose runs. For rollback the Go callback runs before
`down.sql`. An irreversible version returns an error. Test downgrade and
restore before deployment. Version 81 is protected.

## Bundle example

Create `changes/0002_backfill/migration.json` containing
`{"description":"Populate display name","script":true}` and add
`up.sql` with `ALTER TABLE example ADD COLUMN display_name text;`.
The migration may live in a separate Go package in that directory.

```go
// Imports include context, database/sql, embed, io/fs and
// github.com/TonkaGo/TonkaGoCore/migration.

//go:embed changes
var changes embed.FS

func (b *Bundle) Migrations() fs.FS {
    root, err := fs.Sub(changes, "changes")
    if err != nil { panic(err) }
    return migration.Files{FS: root, Scripts: map[string]migration.Steps{
        "0002_backfill": {Migrate: backfill, Verify: verify},
    }}
}

func backfill(ctx context.Context, tx *sql.Tx) error {
    _, err := tx.ExecContext(ctx, "UPDATE example SET display_name = name")
    return err
}

func verify(ctx context.Context, tx *sql.Tx) error {
    var count int
    err := tx.QueryRowContext(ctx, "SELECT count(*) FROM example WHERE display_name IS NULL").Scan(&count)
    if err != nil { return err }
    if count != 0 { return fmt.Errorf("%d missing names", count) }
    return nil
}
```

Core developers register callbacks in `embed.go`. Each callback is compiled
and explicitly bound to the folder name. A missing registration aborts
startup. Scripts run as trusted server code. Use site-aware queries, keep
existing references valid, and never log private content.

## Large file moves

A database rollback cannot undo filesystem or remote writes. Copy into
versioned staging paths, verify checksums, then switch references. Keep old
files until a separate cleanup after acceptance. Run long backfills as
resumable jobs with per-item progress before the final switch. The migration
runner records successful versions, not individual files.
