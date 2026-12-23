package cli

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

const maintenanceUsage = "usage: tonkago maintenance on|off [--site <key>] [--until <time, for example 2026-12-31T18:00:00Z>] | status | serve"

// Maintenance locks and opens websites from the command line.
func Maintenance(ctx context.Context, args []string, stdout io.Writer) error {
	action, siteKey, until, err := maintenanceArgs(args)
	if err != nil {
		return err
	}
	config, err := service.LoadDatabaseConfig()
	if err != nil {
		return err
	}
	pool, err := store.Connect(ctx, config.URL, 1)
	if err != nil {
		return err
	}
	defer pool.Close()
	queries := sqlc.New(pool)
	sites, err := store.NewDocuments(pool, queries).ListSites(ctx)
	if err != nil {
		return err
	}
	return runMaintenance(ctx, service.NewMaintenanceService(store.NewSettings(queries)), sites, action, siteKey, until, stdout)
}

func maintenanceArgs(args []string) (action, siteKey string, until *time.Time, err error) {
	if len(args) == 0 {
		return "", "", nil, fmt.Errorf("%s", maintenanceUsage)
	}
	action = args[0]
	if action != "on" && action != "off" && action != "status" {
		return "", "", nil, fmt.Errorf("unknown action %q\n%s", action, maintenanceUsage)
	}
	for rest := args[1:]; len(rest) > 0; rest = rest[2:] {
		if len(rest) < 2 || rest[1] == "" || action == "status" || (rest[0] == "--until" && action != "on") {
			return "", "", nil, fmt.Errorf("%s", maintenanceUsage)
		}
		switch rest[0] {
		case "--site":
			siteKey = rest[1]
		case "--until":
			end, parseErr := time.Parse(time.RFC3339, rest[1])
			if parseErr != nil {
				return "", "", nil, fmt.Errorf("--until: %w", parseErr)
			}
			until = &end
		default:
			return "", "", nil, fmt.Errorf("unknown flag %q\n%s", rest[0], maintenanceUsage)
		}
	}
	return action, siteKey, until, nil
}

func runMaintenance(ctx context.Context, maintenance *service.MaintenanceService, sites []core.Site, action, siteKey string, until *time.Time, stdout io.Writer) error {
	names := map[int64]string{0: "all websites"}
	siteID := int64(0)
	for _, site := range sites {
		names[site.ID] = site.Key
		if siteKey != "" && site.Key == siteKey {
			siteID = site.ID
		}
	}
	if siteKey != "" && siteID == 0 {
		return fmt.Errorf("unknown website %q", siteKey)
	}
	if action != "status" {
		if err := maintenance.Switch(ctx, siteID, action == "on", until); err != nil {
			return err
		}
	}
	scopes, err := maintenance.List(ctx)
	if err != nil {
		return err
	}
	locked := false
	for _, id := range append([]int64{0}, siteIDs(sites)...) {
		if entry := scopes[id]; entry.Enabled {
			locked = true
			end := ""
			if entry.Until != nil {
				end = ", expected end " + entry.Until.UTC().Format(time.RFC3339)
			}
			_, _ = fmt.Fprintf(stdout, "maintenance: %s locked for visitors%s\n", names[id], end)
		}
	}
	if !locked {
		_, _ = fmt.Fprintln(stdout, "maintenance: all websites are open")
	}
	return nil
}

func siteIDs(sites []core.Site) []int64 {
	ids := make([]int64, 0, len(sites))
	for _, site := range sites {
		ids = append(ids, site.ID)
	}
	return ids
}
