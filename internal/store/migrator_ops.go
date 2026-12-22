package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"
)

// MigrationSet is one independently versioned set of migrations: the
// core (Table empty, goose_db_version) or one bundle (its own
// goose_bundle_<key> table).
type MigrationSet struct {
	// Name is "core" or the bundle key.
	Name string
	// Bundle is true for bundle sets.
	Bundle bool
	FS     fs.FS
}

// MigrationEntry is one migration of a set with its state.
type MigrationEntry struct {
	Version   int64
	Name      string
	Applied   bool
	AppliedAt time.Time
}

// MigrationStep is the outcome of one applied (or reverted) migration.
type MigrationStep struct {
	Version  int64
	Name     string
	Up       bool
	Duration time.Duration
}

// MinRevertVersion is the lowest version `migrate down` may revert to:
// version 81 includes the entire Core schema.
const MinRevertVersion = 81

func (set MigrationSet) minimumVersion() int64 {
	if set.Bundle {
		return 1
	}
	return MinRevertVersion
}

type migrationRunner struct {
	provider *goose.Provider
	sqlDB    *sql.DB
}

func (r *migrationRunner) close() { _ = r.sqlDB.Close() }

// openRunner builds the goose provider of a set, including the
// one-time history transfers the automatic migration does (legacy sqlx
// history for the core, adoption from the core table for bundles), so
// manual commands see the same state as a server start.
func openRunner(ctx context.Context, databaseURL string, set MigrationSet) (*migrationRunner, error) {
	sqlDB, err := openSQLDB(databaseURL)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*migrationRunner, error) {
		_ = sqlDB.Close()
		return nil, err
	}
	var provider *goose.Provider
	if set.Bundle {
		table, err := BundleRegistryTable(set.Name)
		if err != nil {
			return fail(err)
		}
		versionStore, err := database.NewStore(database.DialectPostgres, table)
		if err != nil {
			return fail(fmt.Errorf("migrations (%s): %w", set.Name, err))
		}
		provider, err = goose.NewProvider(goose.DialectCustom, sqlDB, set.FS,
			goose.WithStore(versionStore), goose.WithAllowOutofOrder(true))
		if err != nil {
			return fail(fmt.Errorf("migrations (%s): %w", set.Name, err))
		}
		versions := make([]int64, 0)
		for _, source := range provider.ListSources() {
			versions = append(versions, source.Version)
		}
		if err := adoptBundleHistory(ctx, sqlDB, table, versions); err != nil {
			return fail(fmt.Errorf("migrations (%s): adopt history: %w", set.Name, err))
		}
	} else {
		if err := importSQLxHistory(ctx, sqlDB); err != nil {
			return fail(fmt.Errorf("import legacy sqlx migrations: %w", err))
		}
		provider, err = goose.NewProvider(goose.DialectPostgres, sqlDB, set.FS, goose.WithAllowOutofOrder(true))
		if err != nil {
			return fail(fmt.Errorf("create migration provider: %w", err))
		}
	}
	return &migrationRunner{provider: provider, sqlDB: sqlDB}, nil
}

func stepsOf(results []*goose.MigrationResult) []MigrationStep {
	steps := make([]MigrationStep, 0, len(results))
	for _, result := range results {
		if result == nil || result.Source == nil {
			continue
		}
		steps = append(steps, MigrationStep{
			Version:  result.Source.Version,
			Name:     filepath.Base(result.Source.Path),
			Up:       result.Direction == "up",
			Duration: result.Duration,
		})
	}
	return steps
}

// ListMigrations returns every migration of the set (applied and
// pending) in version order.
func ListMigrations(ctx context.Context, databaseURL string, set MigrationSet) ([]MigrationEntry, error) {
	runner, err := openRunner(ctx, databaseURL, set)
	if err != nil {
		return nil, err
	}
	defer runner.close()
	status, err := runner.provider.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("read migration status: %w", err)
	}
	entries := make([]MigrationEntry, 0, len(status))
	for _, entry := range status {
		entries = append(entries, MigrationEntry{
			Version:   entry.Source.Version,
			Name:      filepath.Base(entry.Source.Path),
			Applied:   entry.State == goose.StateApplied,
			AppliedAt: entry.AppliedAt,
		})
	}
	return entries, nil
}

// MigrateUp applies pending migrations: all of them (version 0 and
// !one), up to and including target (target > 0) or just the next one.
func MigrateUp(ctx context.Context, databaseURL string, set MigrationSet, target int64, one bool) ([]MigrationStep, error) {
	runner, err := openRunner(ctx, databaseURL, set)
	if err != nil {
		return nil, err
	}
	defer runner.close()
	switch {
	case one:
		result, err := runner.provider.UpByOne(ctx)
		if errors.Is(err, goose.ErrNoNextVersion) {
			return nil, nil
		}
		if err != nil {
			return stepsOf([]*goose.MigrationResult{result}), fmt.Errorf("apply migration: %w", err)
		}
		return stepsOf([]*goose.MigrationResult{result}), nil
	case target > 0:
		results, err := runner.provider.UpTo(ctx, target)
		if err != nil {
			return stepsOf(results), fmt.Errorf("apply migrations: %w", err)
		}
		return stepsOf(results), nil
	default:
		results, err := runner.provider.Up(ctx)
		if err != nil {
			return stepsOf(results), fmt.Errorf("apply migrations: %w", err)
		}
		return stepsOf(results), nil
	}
}

// MigrateDown reverts migrations: down to target (target >= MinRevertVersion,
// the target version itself stays applied) or, with target 0, the
// latest applied one.
func MigrateDown(ctx context.Context, databaseURL string, set MigrationSet, target int64) ([]MigrationStep, error) {
	if target != 0 && target < set.minimumVersion() {
		return nil, fmt.Errorf("target version %d is below %d: the base schema cannot be reverted", target, set.minimumVersion())
	}
	runner, err := openRunner(ctx, databaseURL, set)
	if err != nil {
		return nil, err
	}
	defer runner.close()
	if target == 0 {
		current, err := runner.provider.GetDBVersion(ctx)
		if err != nil {
			return nil, fmt.Errorf("read migration version: %w", err)
		}
		if current <= set.minimumVersion() {
			return nil, fmt.Errorf("version %d is the base schema and cannot be reverted", current)
		}
		result, err := runner.provider.Down(ctx)
		if errors.Is(err, goose.ErrNoNextVersion) {
			return nil, nil
		}
		if err != nil {
			return stepsOf([]*goose.MigrationResult{result}), fmt.Errorf("revert migration: %w", err)
		}
		return stepsOf([]*goose.MigrationResult{result}), nil
	}
	results, err := runner.provider.DownTo(ctx, target)
	if err != nil {
		return stepsOf(results), fmt.Errorf("revert migrations: %w", err)
	}
	return stepsOf(results), nil
}

// MigrateApplyVersion runs exactly one migration in the given
// direction, whatever the current state (re-run of a failed one).
func MigrateApplyVersion(ctx context.Context, databaseURL string, set MigrationSet, version int64, up bool) (MigrationStep, error) {
	if !up && version < set.minimumVersion()+1 {
		return MigrationStep{}, fmt.Errorf("version %d is the base schema and cannot be reverted", version)
	}
	runner, err := openRunner(ctx, databaseURL, set)
	if err != nil {
		return MigrationStep{}, err
	}
	defer runner.close()
	result, err := runner.provider.ApplyVersion(ctx, version, up)
	if err != nil {
		return MigrationStep{}, fmt.Errorf("apply version %d: %w", version, err)
	}
	steps := stepsOf([]*goose.MigrationResult{result})
	if len(steps) == 0 {
		return MigrationStep{}, fmt.Errorf("version %d not found", version)
	}
	return steps[0], nil
}

// MigrationLabel renders "0075 website_settings_links" from a file name.
func MigrationLabel(entry MigrationEntry) string {
	return strings.TrimSuffix(entry.Name, ".sql")
}
