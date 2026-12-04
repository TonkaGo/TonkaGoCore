// Run executes the tonkago CLI: serve, migrate, user management and
// cache clear (ARCHITECTURE.md §15). Client projects bootstrap it from
// their thin cmd main (skeleton).
package tonkago

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/pressly/goose/v3"

	"github.com/tonkago/tonkago/internal/admin"
	"github.com/tonkago/tonkago/internal/bricks"
	"github.com/tonkago/tonkago/internal/cache"
	"github.com/tonkago/tonkago/internal/events"
	"github.com/tonkago/tonkago/internal/jobs"
	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/storage"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/sqlc"
	"github.com/tonkago/tonkago/internal/web"
)

// version is overridable at build time with -ldflags.
var version = "0.1.0"

const helpText = `tonkago - self-hosted Go CMS

Usage:
  tonkago serve
  tonkago migrate [status]
  tonkago version
  tonkago user create <username> <email> <display-name> [--admin]
  tonkago user reset-password <username>
  tonkago user list
  tonkago cache clear

Passwords are read from TONKAGO_USER_PASSWORD, never from arguments.`

func Run(args []string, stdout io.Writer) error {
	command := "help"
	if len(args) > 0 {
		command = args[0]
	}
	switch command {
	case "version", "--version", "-V":
		_, _ = fmt.Fprintf(stdout, "tonkago %s\n", version)
		return nil
	case "help", "--help", "-h":
		_, _ = fmt.Fprintln(stdout, helpText)
		return nil
	case "serve":
		return serve(context.Background())
	case "migrate":
		if len(args) > 1 && args[1] == "status" {
			return migrateStatus(context.Background(), stdout)
		}
		return migrate(context.Background(), stdout)
	case "user":
		return userCommand(context.Background(), args[1:], stdout)
	case "cache":
		if len(args) > 1 && args[1] == "clear" {
			return cacheClear(context.Background(), stdout)
		}
		return fmt.Errorf("unknown command: %s\n\n%s", command, helpText)
	default:
		return fmt.Errorf("unknown command: %s\n\n%s", command, helpText)
	}
}

// cacheClear empties the cache; with Redis configured the shared cache
// is flushed (only tonkago-prefixed keys), the in-process memory cache
// resets with the next server restart.
func cacheClear(ctx context.Context, stdout io.Writer) error {
	cacheURL := os.Getenv("TONKAGO_CACHE_URL")
	if cacheURL == "" {
		_, _ = fmt.Fprintln(stdout, "cache: no Redis configured (TONKAGO_CACHE_URL) — the in-process memory cache resets on restart")
		return nil
	}
	appCache, err := cache.NewRedis(ctx, cacheURL, "tonkago:")
	if err != nil {
		return err
	}
	defer func() { _ = appCache.Close() }()
	if err := appCache.Clear(ctx); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(stdout, "cache cleared")
	return nil
}

func migrate(ctx context.Context, stdout io.Writer) error {
	config, err := service.LoadDatabaseConfig()
	if err != nil {
		return err
	}
	pool, err := store.Connect(ctx, config.URL, int32(config.MaxConnections))
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := store.Migrate(ctx, config.URL, MigrationsFS); err != nil {
		return fmt.Errorf("applying migrations: %w", err)
	}
	_, _ = fmt.Fprintln(stdout, "migrations applied")
	return nil
}

func migrateStatus(ctx context.Context, stdout io.Writer) error {
	config, err := service.LoadDatabaseConfig()
	if err != nil {
		return err
	}
	pool, err := store.Connect(ctx, config.URL, int32(config.MaxConnections))
	if err != nil {
		return err
	}
	defer pool.Close()

	status, err := store.MigrationStatus(ctx, config.URL, MigrationsFS)
	if err != nil {
		return err
	}
	applied := 0
	pending := 0
	for _, entry := range status {
		if entry.State == goose.StateApplied {
			applied++
			_, _ = fmt.Fprintf(stdout, "%4d  %-6s  %s  %s\n",
				entry.Source.Version,
				"ok",
				entry.AppliedAt.UTC().Format("2006-01-02 15:04:05.999999999 UTC"),
				entry.Source.Path,
			)
			continue
		}
		pending++
	}
	_, _ = fmt.Fprintf(stdout, "applied: %d, pending: %d\n", applied, pending)
	return nil
}

func serve(ctx context.Context) error {
	config, err := service.LoadConfig()
	if err != nil {
		return err
	}
	if err := initLogging(config.LogFilter); err != nil {
		return err
	}
	if err := config.EnsureDataDirs(); err != nil {
		return fmt.Errorf("creating data directories: %w", err)
	}

	pool, err := store.Connect(ctx, config.DatabaseURL, int32(config.MaxConnections))
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := store.Migrate(ctx, config.DatabaseURL, MigrationsFS); err != nil {
		return fmt.Errorf("applying migrations: %w", err)
	}

	templates, err := render.LoadTemplateEngine(TemplatesFS, config.ThemesDir)
	if err != nil {
		return fmt.Errorf("loading templates: %w", err)
	}

	// Brick extensions live on disk (TONKAGO_BRICKS_DIR): seed the
	// shipped set once, then load everything found there. Editable types
	// keep their core set (embedded, protected) and accept additions
	// from disk.
	if err := bricks.SeedBricks(config.BricksDir); err != nil {
		return fmt.Errorf("seeding bricks: %w", err)
	}
	bricksRegistry, err := bricks.LoadBricks(config.BricksDir)
	if err != nil {
		return fmt.Errorf("loading bricks: %w", err)
	}
	editablesRegistry, err := bricks.LoadEditables(config.EditablesDir)
	if err != nil {
		return fmt.Errorf("loading editables: %w", err)
	}

	queries := sqlc.New(pool)
	auth := service.NewAuthService(store.NewUsers(queries), store.NewAccess(queries))
	sessions := service.NewSessionManager(pool, config.CookieSecure)
	classes := service.NewClassServiceWithMigration(store.NewObjectClasses(queries), store.NewObjects(pool, queries))
	objects := service.NewObjectService(store.NewObjects(pool, queries), store.NewVersions(queries), store.NewObjectClasses(queries))
	languages := service.NewLanguageService(store.NewLanguages(queries))
	users := service.NewUserService(store.NewUsers(queries))
	settings := service.NewSettingsService(store.NewSettings(queries))
	binaryStore, err := storage.NewLocal(config.StorageDir())
	if err != nil {
		return fmt.Errorf("storage: %w", err)
	}
	assetVersions := store.NewAssets(queries)
	assets := service.NewAssetService(assetVersions, assetVersions, binaryStore)
	documents := service.NewDocumentService(store.NewDocuments(pool, queries), store.NewVersions(queries))

	// Studio event hub: services emit element events, connected studio
	// clients receive them as SSE (Mercure-style).
	hub := events.NewHub()
	defer hub.Close()
	objects.SetEmitter(hub.Publish)
	documents.SetEmitter(hub.Publish)
	assets.SetEmitter(hub.Publish)

	// Shared cache: Redis when configured, in-process memory otherwise.
	var appCache cache.Cache
	if config.CacheURL != "" {
		redisCache, cacheErr := cache.NewRedis(ctx, config.CacheURL, "tonkago:")
		if cacheErr != nil {
			return fmt.Errorf("cache: %w", cacheErr)
		}
		appCache = redisCache
		slog.Info("redis cache connected", "url", config.CacheURL)
	} else {
		appCache = cache.NewMemory()
	}
	defer func() { _ = appCache.Close() }()

	// Every document/object mutation invalidates the SSR output cache
	// (conservative: whole-site invalidation; per-path granularity can
	// come later).
	invalidateID, invalidateEvents := hub.Subscribe()
	defer hub.Unsubscribe(invalidateID)
	go func() {
		for event := range invalidateEvents {
			if strings.HasPrefix(event.Type, "document.") ||
				strings.HasPrefix(event.Type, "object.") ||
				strings.HasPrefix(event.Type, "asset.") {
				if err := appCache.InvalidateTags(ctx, "ssr"); err != nil {
					slog.Warn("ssr cache invalidation failed", "error", err)
				}
			}
		}
	}()

	jobManager := jobs.NewManager(hub.Publish)
	defer jobManager.Close()

	state := service.NewAppState(config, pool, auth, sessions, classes, objects, languages, users, settings, assets, documents, service.NewThumbnailConfigService(store.NewThumbnailConfigs(queries)))
	state.Bricks = bricksRegistry
	state.Editables = editablesRegistry
	state.Events = hub
	state.Cache = appCache
	state.Jobs = jobManager

	root := http.NewServeMux()
	webRouter := web.Router(state, templates)
	adminRouter := admin.Router(state, templates)
	root.Handle("/admin", adminRouter)
	root.Handle("/admin/", adminRouter)
	root.Handle("/", webRouter)

	server := &http.Server{Addr: config.BindAddr, Handler: root}
	listener, err := net.Listen("tcp", config.BindAddr)
	if err != nil {
		return fmt.Errorf("binding %s: %w", config.BindAddr, err)
	}
	slog.Info("tonkago listening", "addr", config.BindAddr)

	shutdownCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-shutdownCtx.Done()
		timeout, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(timeout); err != nil {
			slog.Warn("graceful shutdown failed", "error", err)
		}
	}()

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serving: %w", err)
	}
	return nil
}

func userCommand(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		//nolint:staticcheck // the trailing dots belong to the usage text
		return fmt.Errorf("usage: tonkago user create|reset-password|list ...")
	}
	config, err := service.LoadDatabaseConfig()
	if err != nil {
		return err
	}
	pool, err := store.Connect(ctx, config.URL, int32(config.MaxConnections))
	if err != nil {
		return err
	}
	defer pool.Close()

	queries := sqlc.New(pool)
	auth := service.NewAuthService(store.NewUsers(queries), store.NewAccess(queries))
	users := store.NewUsers(queries)

	switch args[0] {
	case "create":
		if len(args) < 2 {
			return fmt.Errorf("username is required")
		}
		if len(args) < 3 {
			return fmt.Errorf("email is required")
		}
		if len(args) < 4 {
			return fmt.Errorf("display name is required")
		}
		username, email, displayName := args[1], args[2], args[3]
		isAdmin := false
		for _, arg := range args {
			if arg == "--admin" {
				isAdmin = true
			}
		}
		password, err := userPassword()
		if err != nil {
			return err
		}
		user, err := auth.CreateUser(ctx, username, email, password, displayName, isAdmin)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "created user %s (id %d)\n", user.Username, user.ID)
	case "reset-password":
		if len(args) < 2 {
			return fmt.Errorf("username is required")
		}
		password, err := userPassword()
		if err != nil {
			return err
		}
		if err := auth.ResetPassword(ctx, args[1], password); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "password updated for %s\n", args[1])
	case "list":
		list, err := users.List(ctx)
		if err != nil {
			return err
		}
		for _, user := range list {
			_, _ = fmt.Fprintf(stdout, "%d\t%s\t%s\n", user.ID, user.Username, user.Email)
		}
	default:
		return fmt.Errorf("unknown user subcommand: %s", args[0])
	}
	return nil
}

func userPassword() (string, error) {
	password, ok := os.LookupEnv("TONKAGO_USER_PASSWORD")
	if !ok {
		return "", fmt.Errorf("set TONKAGO_USER_PASSWORD (never pass passwords on the command line)")
	}
	if len(password) < 8 {
		return "", fmt.Errorf("TONKAGO_USER_PASSWORD must be at least 8 characters")
	}
	return password, nil
}

// initLogging applies TONKAGO_LOG. Only the leading global level is applied
// (per-module directives are not supported).
func initLogging(filter string) error {
	global := filter
	if index := strings.Index(filter, ","); index >= 0 {
		global = filter[:index]
	}
	var level slog.Level
	switch strings.ToLower(strings.TrimSpace(global)) {
	case "trace", "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn", "warning":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	case "off":
		level = slog.LevelError + 8
	default:
		return fmt.Errorf("invalid TONKAGO_LOG filter")
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level})))
	return nil
}
