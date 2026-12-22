package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/migration"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// The same provider powers CLI, startup and extension upgrades. Existing
// flat Goose migrations stay supported alongside version directories.
func migrationProvider(dialect goose.Dialect, db *sql.DB, files fs.FS, opts ...goose.ProviderOption) (*goose.Provider, error) {
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return nil, err
	}
	opts = append(opts, goose.WithSessionLocker(locker), goose.WithAllowOutofOrder(true))
	folders, err := folderScripts(files)
	if err != nil {
		return nil, err
	}
	if len(folders) > 0 {
		opts = append(opts, goose.WithGoMigrations(folders...))
	}
	return goose.NewProvider(dialect, db, files, opts...)
}

func folderScripts(files fs.FS) ([]*goose.Migration, error) {
	var scripts map[string]migration.Steps
	switch v := files.(type) {
	case migration.Files:
		scripts = v.Scripts
	case *migration.Files:
		scripts = v.Scripts
	}
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil, err
	}
	var out []*goose.Migration
	registered := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := e.Name()
		prefix, label, ok := strings.Cut(dir, "_")
		if dir[0] < '0' || dir[0] > '9' {
			continue
		}
		version, err := strconv.ParseInt(prefix, 10, 64)
		if err != nil || !ok || label == "" || version <= 0 {
			return nil, fmt.Errorf("invalid migration directory %q", dir)
		}
		data, err := fs.ReadFile(files, dir+"/migration.json")
		if err != nil {
			return nil, err
		}
		var meta struct {
			Description string
			Script      bool
		}
		if err := json.Unmarshal(data, &meta); err != nil || strings.TrimSpace(meta.Description) == "" {
			return nil, fmt.Errorf("invalid migration.json in %s", dir)
		}
		steps, bound := scripts[dir]
		if bound {
			registered++
		}
		if bound != meta.Script || (bound && steps.Migrate == nil && steps.Verify == nil && steps.Rollback == nil) {
			return nil, fmt.Errorf("migration %s: script registration mismatch", dir)
		}
		read := func(name string) (string, error) {
			b, err := fs.ReadFile(files, dir+"/"+name)
			if errors.Is(err, fs.ErrNotExist) {
				return "", nil
			}
			return strings.TrimSpace(string(b)), err
		}
		up, err := read("up.sql")
		if err != nil {
			return nil, err
		}
		down, err := read("down.sql")
		if err != nil {
			return nil, err
		}
		if up == "" && steps.Migrate == nil {
			return nil, fmt.Errorf("empty migration %s", dir)
		}
		apply := &goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error {
			if up != "" {
				if _, err := tx.ExecContext(ctx, up); err != nil {
					return fmt.Errorf("%s up: %w", dir, err)
				}
			}
			if steps.Migrate != nil {
				if err := steps.Migrate(ctx, tx); err != nil {
					return fmt.Errorf("%s migrate: %w", dir, err)
				}
			}
			if steps.Verify != nil {
				if err := steps.Verify(ctx, tx); err != nil {
					return fmt.Errorf("%s verify: %w", dir, err)
				}
			}
			return nil
		}}
		undo := &goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error {
			if down == "" && steps.Rollback == nil {
				return fmt.Errorf("%s is irreversible", dir)
			}
			if steps.Rollback != nil {
				if err := steps.Rollback(ctx, tx); err != nil {
					return err
				}
			}
			if down != "" {
				_, err := tx.ExecContext(ctx, down)
				return err
			}
			return nil
		}}
		m := goose.NewGoMigration(version, apply, undo)
		m.Source = dir + ".go"
		out = append(out, m)
	}
	if registered != len(scripts) {
		return nil, errors.New("migration script without a matching version folder")
	}
	return out, nil
}
