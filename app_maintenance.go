package tonkago

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
)

// serveMaintenance answers every request with the maintenance page while an
// update has stopped the application (scripts/update.sh). It reads the
// websites and their texts once and then needs no database.
func serveMaintenance(ctx context.Context, bundles []Bundle, templateFuncs template.FuncMap) error {
	config, err := service.LoadConfig()
	if err != nil {
		return err
	}
	themes := render.NewThemeResolver(collectBundleTemplates(bundles), config.ThemesDir, render.WithFuncs(templateFuncs))
	sites, scopes, err := maintenanceData(ctx, config)
	if err != nil {
		// The built-in texts are better than no page.
		slog.WarnContext(ctx, "maintenance texts not readable, using the default", "error", err)
	}
	handler := web.MaintenanceServer(config, themes, func(host string) (*core.Site, *service.Maintenance) {
		site := web.SiteForHost(sites, host)
		ids := []int64{0}
		if site != nil {
			ids = []int64{site.ID, 0}
		}
		for _, id := range ids {
			if entry, ok := scopes[id]; ok && entry.Enabled {
				return site, &entry
			}
		}
		return site, nil
	})
	server := &http.Server{Addr: config.BindAddr, Handler: handler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second}
	stopCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-stopCtx.Done()
		timeout, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(timeout)
	}()
	slog.InfoContext(ctx, "maintenance page listening", "addr", config.BindAddr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("maintenance page: %w", err)
	}
	return nil
}

func maintenanceData(ctx context.Context, config service.Config) ([]core.Site, map[int64]service.Maintenance, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	pool, err := store.Connect(ctx, config.DatabaseURL, 1)
	if err != nil {
		return nil, nil, err
	}
	defer pool.Close()
	queries := sqlc.New(pool)
	sites, err := store.NewDocuments(pool, queries).ListSites(ctx)
	if err != nil {
		return nil, nil, err
	}
	scopes, err := service.NewMaintenanceService(store.NewSettings(queries)).List(ctx)
	return sites, scopes, err
}
