// Command tonkago is the single binary: serve, migrate, user management
// (ARCHITECTURE.md §15).
package main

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

	"github.com/tonkago/tonkago"
	"github.com/tonkago/tonkago/internal/admin"
	"github.com/tonkago/tonkago/internal/bricks"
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

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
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
			_, _ = fmt.Fprintln(stdout, "cache: nothing to clear yet")
			return nil
		}
		return fmt.Errorf("unknown command: %s\n\n%s", command, helpText)
	default:
		return fmt.Errorf("unknown command: %s\n\n%s", command, helpText)
	}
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
	if err := store.Migrate(ctx, config.URL, tonkago.MigrationsFS); err != nil {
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

	status, err := store.MigrationStatus(ctx, config.URL, tonkago.MigrationsFS)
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
	if err := store.Migrate(ctx, config.DatabaseURL, tonkago.MigrationsFS); err != nil {
		return fmt.Errorf("applying migrations: %w", err)
	}

	templates, err := render.LoadTemplateEngine(tonkago.TemplatesFS, config.TemplatesDir())
	if err != nil {
		return fmt.Errorf("loading templates: %w", err)
	}

	// Brick extensions live on disk (data/bricks): seed the shipped set
	// once, then load everything found there. Editable types keep their
	// core set (embedded, protected) and accept additions from disk.
	if err := bricks.SeedBricks(config.BricksDir()); err != nil {
		return fmt.Errorf("seeding bricks: %w", err)
	}
	bricksRegistry, err := bricks.LoadBricks(config.BricksDir())
	if err != nil {
		return fmt.Errorf("loading bricks: %w", err)
	}
	editablesRegistry, err := bricks.LoadEditables(config.EditablesDir())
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
	state := service.NewAppState(config, pool, auth, sessions, classes, objects, languages, users, settings, assets, documents, service.NewThumbnailConfigService(store.NewThumbnailConfigs(queries)))
	state.Bricks = bricksRegistry
	state.Editables = editablesRegistry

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
