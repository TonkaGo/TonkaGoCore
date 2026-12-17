package tonkago

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/tonkago/tonkago/bundle"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store"
)

const migrateHelp = `Usage:
  tonkago migrate                          apply all pending migrations (core, then bundles)
  tonkago migrate status [--core|--bundle <key>]
  tonkago migrate up [--to <version>] [--one] [--core|--bundle <key>]
  tonkago migrate down [--to <version>] --yes [--core|--bundle <key>]
  tonkago migrate redo --yes [--core|--bundle <key>]
  tonkago migrate apply <version> up|down [--yes] [--core|--bundle <key>]

up/status without --core/--bundle cover all sets; --to, --one, down, redo
and apply work on one set (default: core). down and redo revert schema
changes and can lose data: take a database backup first and confirm with
--yes. Version 1 (the base schema) can never be reverted.`

// migrateArgs is the parsed form of "tonkago migrate ...".
type migrateArgs struct {
	action  string // "all", "status", "up", "down", "redo", "apply"
	core    bool
	bundle  string
	target  int64
	one     bool
	yes     bool
	version int64 // apply
	up      bool  // apply direction
}

func parseMigrateArgs(args []string) (migrateArgs, error) {
	parsed := migrateArgs{action: "all"}
	if len(args) == 0 {
		return parsed, nil
	}
	switch args[0] {
	case "status", "up", "down", "redo", "apply":
		parsed.action = args[0]
		args = args[1:]
	case "help", "--help", "-h":
		return parsed, errors.New(migrateHelp) //nolint:staticcheck // help text, printed as is
	}
	var positional []string
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--core":
			parsed.core = true
		case arg == "--one":
			parsed.one = true
		case arg == "--yes" || arg == "-y":
			parsed.yes = true
		case arg == "--bundle" || arg == "--to":
			if i+1 >= len(args) {
				return parsed, fmt.Errorf("%s needs a value", arg)
			}
			i++
			if arg == "--bundle" {
				parsed.bundle = args[i]
			} else {
				version, err := strconv.ParseInt(args[i], 10, 64)
				if err != nil || version < 0 {
					return parsed, fmt.Errorf("invalid version %q", args[i])
				}
				parsed.target = version
			}
		case strings.HasPrefix(arg, "--to="):
			version, err := strconv.ParseInt(strings.TrimPrefix(arg, "--to="), 10, 64)
			if err != nil || version < 0 {
				return parsed, fmt.Errorf("invalid version %q", arg)
			}
			parsed.target = version
		case strings.HasPrefix(arg, "--bundle="):
			parsed.bundle = strings.TrimPrefix(arg, "--bundle=")
		case strings.HasPrefix(arg, "-"):
			return parsed, fmt.Errorf("unknown option %s\n\n%s", arg, migrateHelp)
		default:
			positional = append(positional, arg)
		}
	}
	if parsed.core && parsed.bundle != "" {
		return parsed, errors.New("--core and --bundle cannot be combined")
	}
	if parsed.action == "apply" {
		if len(positional) != 2 {
			return parsed, fmt.Errorf("apply needs <version> up|down\n\n%s", migrateHelp)
		}
		version, err := strconv.ParseInt(positional[0], 10, 64)
		if err != nil || version <= 0 {
			return parsed, fmt.Errorf("invalid version %q", positional[0])
		}
		parsed.version = version
		switch positional[1] {
		case "up":
			parsed.up = true
		case "down":
		default:
			return parsed, fmt.Errorf("direction must be up or down, got %q", positional[1])
		}
	} else if len(positional) > 0 {
		return parsed, fmt.Errorf("unexpected argument %q\n\n%s", positional[0], migrateHelp)
	}
	return parsed, nil
}

// migrationSets returns the core set plus one set per bundle that
// ships migrations.
func migrationSets(bundles []Bundle) []store.MigrationSet {
	sets := []store.MigrationSet{{Name: "core", FS: MigrationsFS}}
	for _, bundleImpl := range bundles {
		provider, ok := bundleImpl.(bundle.MigrationProvider)
		if !ok {
			continue
		}
		sets = append(sets, store.MigrationSet{Name: bundleImpl.Manifest().Key, Bundle: true, FS: provider.Migrations()})
	}
	return sets
}

// selectSets picks the sets an action works on. Reverting and exact
// versions always need one set (core by default).
func selectSets(all []store.MigrationSet, parsed migrateArgs) ([]store.MigrationSet, error) {
	single := parsed.action == "down" || parsed.action == "redo" || parsed.action == "apply" || parsed.target > 0 || parsed.one
	switch {
	case parsed.bundle != "":
		for _, set := range all {
			if set.Bundle && set.Name == parsed.bundle {
				return []store.MigrationSet{set}, nil
			}
		}
		return nil, fmt.Errorf("unknown bundle %q (bundles with migrations: %s)", parsed.bundle, bundleNames(all))
	case parsed.core || single:
		return all[:1], nil
	}
	return all, nil
}

func bundleNames(sets []store.MigrationSet) string {
	names := make([]string, 0, len(sets))
	for _, set := range sets {
		if set.Bundle {
			names = append(names, set.Name)
		}
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

func migrateCommand(ctx context.Context, args []string, stdout io.Writer, bundles []Bundle) error {
	parsed, err := parseMigrateArgs(args)
	if err != nil {
		return err
	}
	config, err := service.LoadDatabaseConfig()
	if err != nil {
		return err
	}
	sets, err := selectSets(migrationSets(bundles), parsed)
	if err != nil {
		return err
	}
	if (parsed.action == "down" || parsed.action == "redo" || (parsed.action == "apply" && !parsed.up)) && !parsed.yes {
		return fmt.Errorf("reverting migrations can lose data: back up the database, then repeat with --yes")
	}
	for _, set := range sets {
		switch parsed.action {
		case "status":
			err = printMigrationStatus(ctx, stdout, config.URL, set)
		case "all", "up":
			var steps []store.MigrationStep
			steps, err = store.MigrateUp(ctx, config.URL, set, parsed.target, parsed.one)
			printSteps(stdout, set, steps, "applied")
		case "down":
			var steps []store.MigrationStep
			steps, err = store.MigrateDown(ctx, config.URL, set, parsed.target)
			printSteps(stdout, set, steps, "reverted")
		case "redo":
			err = redoMigration(ctx, stdout, config.URL, set)
		case "apply":
			var step store.MigrationStep
			step, err = store.MigrateApplyVersion(ctx, config.URL, set, parsed.version, parsed.up)
			if err == nil {
				printSteps(stdout, set, []store.MigrationStep{step}, map[bool]string{true: "applied", false: "reverted"}[parsed.up])
			}
		}
		if err != nil {
			return fmt.Errorf("%s: %w", set.Name, err)
		}
	}
	return nil
}

func printSteps(stdout io.Writer, set store.MigrationSet, steps []store.MigrationStep, verb string) {
	if len(steps) == 0 {
		_, _ = fmt.Fprintf(stdout, "[%s] nothing to do\n", set.Name)
		return
	}
	for _, step := range steps {
		_, _ = fmt.Fprintf(stdout, "[%s] %s %04d %s (%s)\n", set.Name, verb, step.Version, strings.TrimSuffix(step.Name, ".sql"), step.Duration.Round(time.Millisecond))
	}
}

// redoMigration reverts the latest applied migration and applies it
// again (re-run after fixing a migration during development).
func redoMigration(ctx context.Context, stdout io.Writer, databaseURL string, set store.MigrationSet) error {
	steps, err := store.MigrateDown(ctx, databaseURL, set, 0)
	printSteps(stdout, set, steps, "reverted")
	if err != nil || len(steps) == 0 {
		return err
	}
	step, err := store.MigrateApplyVersion(ctx, databaseURL, set, steps[0].Version, true)
	if err != nil {
		return err
	}
	printSteps(stdout, set, []store.MigrationStep{step}, "applied")
	return nil
}

func printMigrationStatus(ctx context.Context, stdout io.Writer, databaseURL string, set store.MigrationSet) error {
	entries, err := store.ListMigrations(ctx, databaseURL, set)
	if err != nil {
		return err
	}
	applied, pending := 0, 0
	_, _ = fmt.Fprintf(stdout, "[%s]\n", set.Name)
	for _, entry := range entries {
		if entry.Applied {
			applied++
			// The core's squashed base keeps the output readable: only
			// the last applied ones and all pending ones are listed.
			continue
		}
		pending++
		_, _ = fmt.Fprintf(stdout, "  %04d  pending  %s\n", entry.Version, store.MigrationLabel(entry))
	}
	shown := 0
	for i := len(entries) - 1; i >= 0 && shown < 5; i-- {
		if entries[i].Applied {
			_, _ = fmt.Fprintf(stdout, "  %04d  ok       %s  %s\n", entries[i].Version, entries[i].AppliedAt.UTC().Format("2006-01-02 15:04:05 UTC"), store.MigrationLabel(entries[i]))
			shown++
		}
	}
	_, _ = fmt.Fprintf(stdout, "  applied: %d, pending: %d\n", applied, pending)
	return nil
}
