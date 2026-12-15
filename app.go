// Run executes the tonkago CLI: serve, migrate, user management and
// cache clear (ARCHITECTURE.md Ãƒâ€šÃ‚Â§15). Client projects bootstrap it from
// their thin cmd main (skeleton).
package tonkago

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/pressly/goose/v3"

	"github.com/tonkago/tonkago/bundle"
	"github.com/tonkago/tonkago/internal/admin"
	"github.com/tonkago/tonkago/internal/cache"
	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/editables"
	"github.com/tonkago/tonkago/internal/events"
	"github.com/tonkago/tonkago/internal/hooks"
	"github.com/tonkago/tonkago/internal/jobs"
	"github.com/tonkago/tonkago/internal/mail"
	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/search"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/storage"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/sqlc"
	"github.com/tonkago/tonkago/internal/web"
	"github.com/tonkago/tonkago/site"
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
  tonkago translations install [--overwrite]
  tonkago assets cleanup-orphans [--apply]

Passwords are read from TONKAGO_USER_PASSWORD, never from arguments.`

func Run(args []string, stdout io.Writer, options ...RunOption) error {
	runConfig := &runOptions{}
	for _, option := range options {
		option(runConfig)
	}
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
		controllers, err := site.NewRegistry(runConfig.controllers)
		if err != nil {
			return err
		}
		return serve(context.Background(), controllers, runConfig.hooks, runConfig.templateFuncs, runConfig.scheduler, runConfig.bundles...)
	case "migrate":
		if len(args) > 1 && args[1] == "status" {
			return migrateStatus(context.Background(), stdout)
		}
		return migrate(context.Background(), stdout)
	case "user":
		return userCommand(context.Background(), args[1:], stdout)
	case "assets":
		if len(args) > 1 && args[1] == "cleanup-orphans" {
			return assetsCleanupOrphans(context.Background(), args[2:], stdout)
		}
		return fmt.Errorf("unknown command: %s\n\n%s", command, helpText)
	case "cache":
		if len(args) > 1 && args[1] == "clear" {
			return cacheClear(context.Background(), stdout)
		}
		return fmt.Errorf("unknown command: %s\n\n%s", command, helpText)
	case "translations":
		if len(args) > 1 && args[1] == "install" {
			return translationsInstall(context.Background(), args[2:], runConfig.bundles, stdout)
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
		_, _ = fmt.Fprintln(stdout, "cache: no Redis configured (TONKAGO_CACHE_URL) \u2014 the in-process memory cache resets on restart")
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

// assetsCleanupOrphans removes files on disk that no asset references
// any more (orphaned storage blobs, stale video renditions and
// thumbnails of deleted assets, abandoned chunk-upload sessions and
// assemble temp files). It is a MANUAL maintenance command: without
// --apply it only lists what would be deleted (dry-run), so nothing
// disappears automatically. Files that match no known layout are
// counted as unclassified and never touched.
func assetsCleanupOrphans(ctx context.Context, args []string, stdout io.Writer) error {
	apply := false
	for _, arg := range args {
		switch arg {
		case "--apply":
			apply = true
		default:
			return fmt.Errorf("unknown flag: %s\n\n%s", arg, helpText)
		}
	}
	dbConfig, err := service.LoadDatabaseConfig()
	if err != nil {
		return err
	}
	pool, err := store.Connect(ctx, dbConfig.URL, int32(dbConfig.MaxConnections))
	if err != nil {
		return err
	}
	defer pool.Close()

	dataDir := os.Getenv("TONKAGO_DATA_DIR")
	if dataDir == "" {
		dataDir = "./var"
	}
	assets := store.NewAssets(pool, sqlc.New(pool))
	keys, err := assets.ReferencedStorageKeys(ctx)
	if err != nil {
		return err
	}
	referenced := make(map[string]bool, len(keys))
	for _, key := range keys {
		referenced[key] = true
	}
	ids, err := assets.AllAssetIDs(ctx)
	if err != nil {
		return err
	}
	assetIDs := make(map[int64]bool, len(ids))
	for _, id := range ids {
		assetIDs[id] = true
	}

	type orphan struct {
		path  string
		size  int64
		group string
	}
	var orphans []orphan
	unclassified := 0
	blobPattern := regexp.MustCompile(`^[0-9a-f]{2}/[0-9a-f]{2}/[0-9a-f]{64}\.[a-z0-9]+$`)

	storageRoot := filepath.Join(dataDir, "storage")
	walkErr := filepath.WalkDir(storageRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == storageRoot {
				return err
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(storageRoot, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		var size int64
		if info, err := entry.Info(); err == nil {
			size = info.Size()
		}
		switch {
		case referenced[rel]:
			// Still in use.
		case strings.HasPrefix(rel, "video-thumbs/"):
			orphans = append(orphans, orphan{path: path, size: size, group: "video-renditions"})
		case strings.HasPrefix(rel, "thumbs/"):
			parts := strings.Split(rel, "/")
			owner, parseErr := strconv.ParseInt(parts[1], 10, 64)
			if parseErr == nil && !assetIDs[owner] {
				orphans = append(orphans, orphan{path: path, size: size, group: "thumbs-of-deleted-assets"})
			} else if parseErr != nil {
				unclassified++
			}
		case blobPattern.MatchString(rel):
			orphans = append(orphans, orphan{path: path, size: size, group: "storage-blobs"})
		default:
			unclassified++
		}
		return nil
	})
	if walkErr != nil {
		return fmt.Errorf("walk storage: %w", walkErr)
	}

	// Abandoned chunk sessions and assemble temp files under cache/.
	cacheDir := filepath.Join(dataDir, "cache")
	if sessions, err := os.ReadDir(filepath.Join(cacheDir, "chunks")); err == nil {
		for _, session := range sessions {
			if !session.IsDir() {
				continue
			}
			dirPath := filepath.Join(cacheDir, "chunks", session.Name())
			var size int64
			_ = filepath.WalkDir(dirPath, func(path string, entry fs.DirEntry, err error) error {
				if err == nil && !entry.IsDir() {
					if info, err := entry.Info(); err == nil {
						size += info.Size()
					}
				}
				return nil
			})
			orphans = append(orphans, orphan{path: dirPath, size: size, group: "chunk-sessions"})
		}
	}
	if entries, err := os.ReadDir(cacheDir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasPrefix(entry.Name(), "assemble-") {
				continue
			}
			var size int64
			if info, err := entry.Info(); err == nil {
				size = info.Size()
			}
			orphans = append(orphans, orphan{path: filepath.Join(cacheDir, entry.Name()), size: size, group: "assemble-temps"})
		}
	}

	groups := []string{"storage-blobs", "video-renditions", "thumbs-of-deleted-assets", "chunk-sessions", "assemble-temps"}
	mode := "dry-run (nichts gelöscht, mit --apply ausführen)"
	if apply {
		mode = "apply"
	}
	_, _ = fmt.Fprintf(stdout, "orphan cleanup [%s] data=%s\n", mode, dataDir)
	var totalBytes int64
	for _, group := range groups {
		count := 0
		var bytes int64
		for _, entry := range orphans {
			if entry.group == group {
				count++
				bytes += entry.size
			}
		}
		if count > 0 {
			_, _ = fmt.Fprintf(stdout, "  %s: %d, %d bytes\n", group, count, bytes)
			totalBytes += bytes
		}
	}
	_, _ = fmt.Fprintf(stdout, "  unclassified (never deleted): %d files\n", unclassified)
	shown := 0
	for _, entry := range orphans {
		if shown >= 20 {
			_, _ = fmt.Fprintf(stdout, "  ... und %d weitere\n", len(orphans)-shown)
			break
		}
		_, _ = fmt.Fprintf(stdout, "  %s (%s, %d bytes)\n", entry.path, entry.group, entry.size)
		shown++
	}
	if !apply {
		_, _ = fmt.Fprintln(stdout, "Dry-Run: nichts gelöscht. Mit --apply werden die oben gelisteten Dateien entfernt.")
		return nil
	}
	failures := 0
	for _, entry := range orphans {
		var err error
		if entry.group == "chunk-sessions" {
			err = os.RemoveAll(entry.path)
		} else {
			err = os.Remove(entry.path)
		}
		if err != nil {
			failures++
			_, _ = fmt.Fprintf(stdout, "failed to remove %s: %v\n", entry.path, err)
		}
	}
	_, _ = fmt.Fprintf(stdout, "cleanup done: %d removed (%d bytes), %d failures\n", len(orphans)-failures, totalBytes, failures)
	if failures > 0 {
		return fmt.Errorf("cleanup-orphans: %d removals failed", failures)
	}
	return nil
}

// translationsInstall writes the shipped translation catalogs (core
// studio texts, bundle catalogs, brick manifest texts) into the
// database. Missing keys only unless --overwrite is given; the serve
// process no longer touches translations on startup.
func translationsInstall(ctx context.Context, args []string, bundles []Bundle, stdout io.Writer) error {
	overwrite := false
	for _, arg := range args {
		switch arg {
		case "--overwrite":
			overwrite = true
		default:
			return fmt.Errorf("unknown flag: %s\n\n%s", arg, helpText)
		}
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

	catalogRows, err := StudioCatalogs()
	if err != nil {
		return err
	}
	catalogRows = append(catalogRows, collectBundleCatalogs(bundles)...)
	appConfig, err := service.LoadConfig()
	if err != nil {
		return err
	}
	bricksRegistry, err := editables.LoadAreaBricks(appConfig.BricksDir, collectBundleBricks(bundles)...)
	if err != nil {
		return fmt.Errorf("loading bricks: %w", err)
	}
	brickRows, err := service.BrickTranslationRows(bricksRegistry.Types())
	if err != nil {
		return fmt.Errorf("building brick translation rows: %w", err)
	}
	catalogRows = append(catalogRows, brickRows...)

	settings := service.NewSettingsService(store.NewSettings(sqlc.New(pool)))
	installed, err := settings.InstallCatalog(ctx, catalogRows, overwrite)
	if err != nil {
		return fmt.Errorf("installing translation catalogs: %w", err)
	}
	_, _ = fmt.Fprintf(stdout, "translation catalogs installed: %d keys written (%d rows, overwrite=%v)\n", installed, len(catalogRows), overwrite)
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

func serve(ctx context.Context, controllers *site.Registry, hookRegistrations []HookRegistration, templateFuncs template.FuncMap, scheduler *jobs.Scheduler, bundles ...Bundle) error {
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

	// Lifecycle hooks: host options and bundles veto (before) or
	// observe (after) element mutations (ARCHITECTURE.md
	// Ãƒâ€šÃ‚Â§Erweiterbarkeit).
	hookRegistry := hooks.NewRegistry()
	if err := registerHooks(hookRegistry, hookRegistrations); err != nil {
		return err
	}
	for _, bundleImpl := range bundles {
		if provider, ok := bundleImpl.(HookProvider); ok {
			if err := registerHooks(hookRegistry, provider.Hooks()); err != nil {
				return err
			}
		}
		if provider, ok := bundleImpl.(FieldTypeProvider); ok {
			for _, spec := range provider.FieldTypes() {
				if err := RegisterFieldType(spec); err != nil {
					return fmt.Errorf("registering bundle field type %s: %w", spec.Name, err)
				}
			}
		}
	}

	pool, err := store.Connect(ctx, config.DatabaseURL, int32(config.MaxConnections))
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := store.Migrate(ctx, config.DatabaseURL, MigrationsFS); err != nil {
		return fmt.Errorf("applying migrations: %w", err)
	}
	// Bundle migrations share the core version space; they run after
	// the core set so a bundle can build on core tables.
	for _, bundleImpl := range bundles {
		provider, ok := bundleImpl.(bundle.MigrationProvider)
		if !ok {
			continue
		}
		if err := store.Migrate(ctx, config.DatabaseURL, provider.Migrations()); err != nil {
			return fmt.Errorf("applying bundle migrations (%s): %w", bundleImpl.Manifest().Key, err)
		}
	}

	templates, err := render.LoadTemplateEngine(nil, config.ThemesDir, render.WithFuncs(templateFuncs))
	if err != nil {
		return fmt.Errorf("loading templates: %w", err)
	}
	wysiwygStyles, err := service.LoadWysiwygStyles(config.ThemesDir)
	if err != nil {
		return fmt.Errorf("loading WYSIWYG styles: %w", err)
	}

	// Brick extensions live ONLY on disk (TONKAGO_BRICKS_DIR) and come
	// from the separate TonkaGoBricks repository (editor-style area
	// bricks, customer-owned). The core ships no bricks. Editable types
	// keep their core set (embedded, protected) and accept additions
	// from disk.
	bricksRegistry, err := editables.LoadAreaBricks(config.BricksDir, collectBundleBricks(bundles)...)
	if err != nil {
		return fmt.Errorf("loading bricks: %w", err)
	}
	if len(bricksRegistry.Types()) == 0 {
		slog.Warn("no bricks found \u2014 clone github.com/TonkaGo/TonkaGoBricks into TONKAGO_BRICKS_DIR or register a bundle with bricks",
			"dir", config.BricksDir)
	}
	editablesRegistry, err := editables.LoadEditables(config.EditablesDir)
	if err != nil {
		return fmt.Errorf("loading editables: %w", err)
	}

	queries := sqlc.New(pool)
	auth := service.NewAuthService(store.NewUsers(queries), store.NewAccess(queries))
	sessions := service.NewSessionManager(pool, config.CookieSecure)
	classes := service.NewClassServiceWithMigration(store.NewObjectClasses(queries), store.NewObjects(pool, queries))
	objects := service.NewObjectService(store.NewObjects(pool, queries), store.NewVersions(queries), store.NewObjectClasses(queries))
	languageStore := store.NewLanguages(queries)
	languages := service.NewLanguageService(languageStore)
	objects.SetDefaultLanguageProvider(languageStore)
	// Mandatory language rule: required localized fields must be filled
	// in every mandatory language (save/restore/publish).
	objects.SetMandatoryLanguages(languages)
	users := service.NewUserService(store.NewUsers(queries))
	settings := service.NewSettingsService(store.NewSettings(queries))

	binaryStore, err := storage.NewLocal(config.StorageDir())
	if err != nil {
		return fmt.Errorf("storage: %w", err)
	}
	assetVersions := store.NewAssets(pool, queries)
	objects.SetRelationTargets(assetVersions, store.NewDocuments(pool, queries))
	assets := service.NewAssetService(assetVersions, assetVersions, binaryStore)
	documentStore := store.NewDocuments(pool, queries)
	documents := service.NewDocumentService(documentStore, store.NewVersions(queries))
	documents.SetBrickAssets(assets)
	documents.SetBrickObjects(objects, classes)
	documents.SetHooks(hookRegistry)
	objects.SetHooks(hookRegistry)
	assets.SetHooks(hookRegistry)

	// Element extras (properties/tags/notes) shared by all element kinds;
	// relation properties are validated against the three trees.
	extrasStore := store.NewElementExtras(queries, store.NewDocuments(pool, queries), assetVersions, store.NewObjects(pool, queries))
	extraValidator := func(ctx context.Context, access core.UserAccess, propertyType, data string) error {
		switch propertyType {
		case core.ElementKindDocument, core.ElementKindAsset, core.ElementKindObject:
		default:
			return nil
		}
		id, parseErr := strconv.ParseInt(data, 10, 64)
		if parseErr != nil || id < 1 {
			return &service.ValidationError{Message: "Relation-Property erwartet eine Element-ID.", Fields: map[string][]string{"data": {data}}}
		}
		// Existence is probed under the caller's access: targets
		// outside their view rights read as missing (no oracle).
		var exists bool
		switch propertyType {
		case core.ElementKindDocument:
			document, err := documents.Get(ctx, access, id)
			exists = err == nil && document != nil
		case core.ElementKindAsset:
			asset, err := assets.Get(ctx, access, id)
			exists = err == nil && asset != nil
		case core.ElementKindObject:
			object, err := objects.Get(ctx, access, id)
			exists = err == nil && object != nil
		}
		if !exists {
			return &service.ValidationError{Message: "Ziel-Element existiert nicht.", Fields: map[string][]string{"data": {data}}}
		}
		return nil
	}
	elementExtras := service.NewElementExtrasService(extrasStore, extraValidator)
	// Element deletion cleanup: extras plus edit locks (wired after the
	// lock service below).
	documents.SetExtrasCleanup(elementExtras.CleanupElement)
	objects.SetExtrasCleanup(elementExtras.CleanupElement)
	assets.SetExtrasCleanup(elementExtras.CleanupElement)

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

	thumbnails := service.NewThumbnailConfigService(store.NewThumbnailConfigs(queries))
	documents.SetBrickThumbnails(thumbnails)

	// Shipped catalog rows stay available for the studio translations
	// API; installation runs through `tonkago translations install` and
	// the API endpoint.
	catalogRows, err := StudioCatalogs()
	if err != nil {
		return fmt.Errorf("loading translation catalogs: %w", err)
	}
	catalogRows = append(catalogRows, collectBundleCatalogs(bundles)...)
	brickRows, err := service.BrickTranslationRows(bricksRegistry.Types())
	if err != nil {
		return fmt.Errorf("building brick translation rows: %w", err)
	}
	catalogRows = append(catalogRows, brickRows...)

	state := service.NewAppState(config, pool, auth, sessions, classes, objects, languages, users, settings, assets, documents, thumbnails)
	state.PageControllers = controllers
	state.WysiwygStyles = wysiwygStyles
	state.Bricks = bricksRegistry
	state.Editables = editablesRegistry
	state.Events = hub
	state.Cache = appCache
	state.Jobs = jobManager
	if scheduler == nil {
		scheduler = jobs.NewScheduler()
	}
	state.Scheduler = scheduler
	if state.VideoThumbnails != nil {
		state.VideoThumbnails.SetJobs(jobManager)
	}
	state.TranslationCatalogs = catalogRows

	// Security services: second-factor state, passkeys, OIDC login.
	// All three are optional and nil-safe in the handlers; a broken
	// OIDC discovery logs and leaves password login untouched.
	userStore := store.NewUsers(queries)
	securityService := service.NewSecurityService(store.NewSecurity(queries), userStore)
	state.Security = securityService
	{
		rpOrigin := config.WebAuthnRPOrigin
		rpID := config.WebAuthnRPID
		if rpOrigin == "" {
			rpOrigin = "http://" + config.BindAddr
			if config.CookieSecure {
				rpOrigin = "https://" + config.BindAddr
			}
		}
		if rpID == "" {
			rpID = strings.TrimPrefix(strings.TrimPrefix(rpOrigin, "https://"), "http://")
			if idx := strings.Index(rpID, "/"); idx >= 0 {
				rpID = rpID[:idx]
			}
			if idx := strings.Index(rpID, ":"); idx >= 0 {
				rpID = rpID[:idx]
			}
		}
		passkeys, passkeyErr := service.NewPasskeyService(service.PasskeyConfig{
			RPID: rpID, Origin: rpOrigin, RPName: config.WebAuthnRPName, Enabled: true,
		}, securityService)
		if passkeyErr != nil {
			slog.Warn("passkeys disabled (invalid relying-party config)", "err", passkeyErr)
		} else {
			state.Passkeys = passkeys
		}
	}
	if config.OIDCIssuer != "" && config.OIDCClientID != "" {
		oidcService, oidcErr := service.NewOIDCService(ctx, service.OIDCConfig{
			Issuer: config.OIDCIssuer, ClientID: config.OIDCClientID,
			ClientSecret: config.OIDCClientSecret, ProviderKey: config.OIDCProviderKey,
			RedirectURL:   oidcRedirectURL(config.WebAuthnRPOrigin, config.BindAddr, config.CookieSecure),
			AllowEmailJIT: config.OIDCAllowEmailJIT,
		}, securityService, userStore)
		if oidcErr != nil {
			slog.Warn("OIDC login disabled (discovery failed)", "err", oidcErr)
		} else {
			state.OIDC = oidcService
		}
	}

	// Version retention cleanup: the effective retention resolves ENV
	// precedence over the studio settings; the job runs hourly with an
	// advisory lock (multi-instance safe).
	envVersionOverrides := config.VersionsEnvOverrides()
	versionService := service.NewVersionService(store.NewVersions(queries), config.Retention())
	versionService.SetRetentionProvider(func(ctx context.Context) (service.VersionRetention, error) {
		resolve := func(setting string, fallback int) int {
			if override, ok := envVersionOverrides[setting]; ok {
				return override
			}
			if value, ok := state.Settings.IntOf(ctx, setting); ok && value > 0 {
				return value
			}
			return fallback
		}
		return service.VersionRetention{
			KeepStepsDocuments: resolve("versions.keep_steps_documents", config.VersionsKeepStepsDocuments),
			KeepDaysDocuments:  resolve("versions.keep_days_documents", config.VersionsKeepDaysDocuments),
			KeepStepsAssets:    resolve("versions.keep_steps_assets", config.VersionsKeepStepsAssets),
			KeepDaysAssets:     resolve("versions.keep_days_assets", config.VersionsKeepDaysAssets),
			KeepStepsObjects:   resolve("versions.keep_steps_objects", config.VersionsKeepStepsObjects),
			KeepDaysObjects:    resolve("versions.keep_days_objects", config.VersionsKeepDaysObjects),
		}, nil
	})
	state.Versions = versionService
	state.ElementExtras = elementExtras

	// Recycle bin: element services write snapshots on delete, the
	// service restores them at their original parent.
	recycleStore := store.NewRecycleBin(queries)
	documents.SetRecycleBin(func(ctx context.Context, entry core.NewRecycleBinEntry) { _, _ = recycleStore.Insert(ctx, entry) })
	objects.SetRecycleBin(func(ctx context.Context, entry core.NewRecycleBinEntry) { _, _ = recycleStore.Insert(ctx, entry) })
	assets.SetRecycleBin(func(ctx context.Context, entry core.NewRecycleBinEntry) { _, _ = recycleStore.Insert(ctx, entry) })
	restorers := map[string]service.ElementRestorer{
		core.ElementKindDocument: func(ctx context.Context, kind, elementType, payload string, userID int64) (string, error) {
			return restoreDocument(ctx, state, payload, userID)
		},
		core.ElementKindAsset: func(ctx context.Context, kind, elementType, payload string, userID int64) (string, error) {
			return restoreAsset(ctx, state, payload, userID)
		},
		core.ElementKindObject: func(ctx context.Context, kind, elementType, payload string, userID int64) (string, error) {
			return restoreObject(ctx, state, payload, userID)
		},
	}
	state.RecycleBin = service.NewRecycleBinService(recycleStore, restorers)
	dependencies := store.NewDependencies(queries, store.NewDocuments(pool, queries), assetVersions, store.NewObjects(pool, queries))
	dependencies.SetBrickTypes(bricksRegistry)
	state.Dependencies = service.NewDependenciesService(dependencies)
	state.Dependencies.SetObjectService(objects)
	state.Dependencies.SetTreeServices(documents, assets)
	state.Roles = store.NewRoles(queries)
	auth.SetRateLimiter(service.NewLoginRateLimiter(queries))
	state.Notifications = service.NewNotificationsService(store.NewNotifications(queries))
	assets.SetSharing(state.Notifications, store.NewUsers(queries))
	workflowDefinitions, err := service.LoadWorkflowDefinitions(config.WorkflowsFile)
	if err != nil {
		return fmt.Errorf("loading workflows: %w", err)
	}
	workflowStates := store.NewWorkflowStates(queries)
	state.Workflows = service.NewWorkflowService(workflowStates, workflowDefinitions)
	state.Redirects = store.NewRedirects(queries)
	state.Schedules = service.NewScheduleService(store.NewSchedules(queries), documents, objects)
	// Field collections: definitions plus the deep validation lookup of
	// the object service.
	fieldCollections := service.NewFieldCollectionService(store.NewFieldCollections(queries))
	state.SelectOptions = service.NewSelectOptionService(store.NewSelectOptions(queries))
	state.SelectOptions.SetClassLister(store.NewObjectClasses(queries))
	state.QuantityValues = service.NewQuantityValueService(store.NewQuantityValues(queries))
	state.FieldCollections = fieldCollections
	objects.SetCollectionStore(store.NewFieldCollections(queries))
	objects.SetSelectOptions(state.SelectOptions)
	objects.EnableInheritanceWrites()
	// Mail sending: SMTP config from the environment, the log in the
	// database, the body rendered through the site email theme.
	state.Mails = service.NewMailService(config, mail.NewSender(), store.NewEmailLogs(queries),
		func(ctx context.Context, document *core.Document, editables []core.DocumentEditable, bodyHTML string, data map[string]any) (string, error) {
			if strings.HasPrefix(document.Template, "site/emails/") {
				view := render.NewDocumentView(ctx, editables, state.Bricks, state.Editables,
					func(id, _ string) string { return "/asset/" + id }, false, state.Objects)
				emailLanguages, langErr := state.Languages.List(ctx)
				if langErr != nil {
					return "", fmt.Errorf("load email languages: %w", langErr)
				}
				view.SetLanguageSupport(render.BuildLanguageSupport(emailLanguages,
					func(code string) ([]core.Translation, error) {
						return state.Settings.TranslationsByLanguage(ctx, code)
					},
					func(key string) string { return state.Settings.ValueOf(ctx, key) },
					document.Language,
				))
				view.SetTranslationRecorder(state.Settings.RecordTranslation)
				view.SetAssetLookup(func(ctx context.Context, id int64) (*core.Asset, error) {
					if state.Assets == nil {
						return nil, fmt.Errorf("asset service unavailable")
					}
					return state.Assets.Get(ctx, core.UserAccess{IsAdmin: true}, id)
				})
				view.SetAssetFolderImages(func(ctx context.Context, id int64) ([]int64, error) {
					return state.Assets.FolderImages(ctx, core.UserAccess{IsAdmin: true}, id)
				})
				view.SetAssetFolderAssets(func(ctx context.Context, id int64, recursive bool, kind string) ([]core.Asset, error) {
					if state.Assets == nil {
						return nil, fmt.Errorf("asset service unavailable")
					}
					return state.Assets.FolderAssets(ctx, core.UserAccess{IsAdmin: true}, id, recursive, kind)
				})
				return templates.Render(document.Template, map[string]any{
					"Subject":  document.EmailSubject,
					"Data":     data,
					"SiteName": state.Settings.ValueOf(ctx, "site_name"),
					"Doc":      view,
				})
			}
			output, err := templates.Render("site/email.html", map[string]any{
				"Subject":  document.EmailSubject,
				"Body":     template.HTML(bodyHTML),
				"SiteName": state.Settings.ValueOf(ctx, "site_name"),
			})
			if errors.Is(err, render.ErrTemplateMissing) {
				slog.WarnContext(ctx, "legacy email template missing; using default wrapper")
				return fmt.Sprintf("<html><body><h1>%s</h1>\n%s\n</body></html>", template.HTMLEscapeString(document.EmailSubject), bodyHTML), nil
			}
			return output, err
		}, documents)
	// Debug mail redirect: an explicit ENV value always wins; the
	// studio setting applies when no ENV redirect is set.
	envDebugTo := config.MailDebugTo
	state.Mails.SetDebugRedirect(func(ctx context.Context) ([]string, string, error) {
		if envDebugTo != "" {
			recipients, err := service.ParseDebugRecipients(envDebugTo)
			return recipients, "env", err
		}
		value := state.Settings.ValueOf(ctx, "mail.debug_to")
		if strings.TrimSpace(value) == "" {
			return nil, "", nil
		}
		recipients, err := service.ParseDebugRecipients(value)
		return recipients, "studio", err
	})
	documents.SetSchedulesCleanup(state.Schedules.CleanupElement)
	documents.SetBricks(bricksRegistry)
	objects.SetSchedulesCleanup(state.Schedules.CleanupElement)

	// Newsletter pipeline: recipient selection, campaign start (frozen
	// snapshots) and the management view. The dispatcher below drains
	// the queue; the global throttle enforces the hourly send rate.
	if state.Mails != nil {
		newsletterQueue := store.NewNewsletterQueue(pool, queries)
		state.NewsletterSelector = service.NewNewsletterRecipientSelector(
			store.NewNewsletterRecipientSource(pool, queries), classes, documents)
		state.NewsletterCampaigns = service.NewNewsletterCampaignService(
			state.NewsletterSelector, state.Mails, documentStore, newsletterQueue)
		state.NewsletterManagement = service.NewNewsletterManagement(newsletterQueue, documents)
		state.NewsletterWorker = service.NewNewsletterWorker(newsletterQueue, state.Mails)
		state.NewsletterCampaigns.SetObjects(objects)
		state.NewsletterManagement.SetObjects(objects)
	}

	// Bundle host: the public service surface bundles may call. Injected
	// into HostAware bundles before any handler runs.
	host := &bundleHost{objects: objects, classes: classes, mails: state.Mails, documents: documents, scheduler: scheduler, jobs: jobManager}
	for _, bundleImpl := range bundles {
		if aware, ok := bundleImpl.(bundle.HostAware); ok {
			aware.BindHost(host)
		}
	}
	// Edit locks: one advisory lock per element; the loader resolves
	// rights through the element services.
	elementPathLoader := func(ctx context.Context, access core.UserAccess, kind string, id int64) (string, error) {
		switch kind {
		case core.ElementKindDocument:
			document, err := documents.Get(ctx, access, id)
			if err != nil {
				return "", err
			}
			if document == nil {
				return "", core.ErrNotFound
			}
			return document.Path, nil
		case core.ElementKindAsset:
			asset, err := assets.Get(ctx, access, id)
			if err != nil {
				return "", err
			}
			if asset == nil {
				return "", core.ErrNotFound
			}
			return asset.Path, nil
		default:
			object, err := objects.Get(ctx, access, id)
			if err != nil {
				return "", err
			}
			if object == nil {
				return "", core.ErrNotFound
			}
			return object.Path, nil
		}
	}
	state.EditLocks = service.NewEditLockService(store.NewEditLocks(queries), usernameLookup(state), elementPathLoader)
	locksCleanup := state.EditLocks.CleanupElement
	documents.SetExtrasCleanup(func(ctx context.Context, kind string, id int64) error {
		if err := elementExtras.CleanupElement(ctx, kind, id); err != nil {
			return err
		}
		return locksCleanup(ctx, kind, id)
	})
	objects.SetExtrasCleanup(func(ctx context.Context, kind string, id int64) error {
		if err := elementExtras.CleanupElement(ctx, kind, id); err != nil {
			return err
		}
		return locksCleanup(ctx, kind, id)
	})
	assets.SetExtrasCleanup(func(ctx context.Context, kind string, id int64) error {
		if err := elementExtras.CleanupElement(ctx, kind, id); err != nil {
			return err
		}
		return locksCleanup(ctx, kind, id)
	})
	// Lock janitor: expired locks vanish within a minute (cron job).
	if err := scheduler.Register(jobs.CronJob{
		Name: "core:editlock-janitor", Bundle: "core", Every: time.Minute,
		Run: func(ctx context.Context) error {
			if _, err := state.EditLocks.CleanupExpired(ctx); err != nil {
				slog.Warn("edit lock janitor failed", "error", err)
				return err
			}
			return nil
		},
	}); err != nil {
		return fmt.Errorf("register editlock janitor job: %w", err)
	}
	documents.SetWorkflowCleanup(state.Workflows.CleanupElement)
	objects.SetWorkflowCleanup(state.Workflows.CleanupElement)
	assets.SetWorkflowCleanup(state.Workflows.CleanupElement)

	// Element search (OpenSearch when configured): the event wiring
	// keeps the index fresh, /search/reindex reloads everything as a
	// background job.
	if config.SearchURL != "" {
		state.Search = wireSearch(ctx, state, hub)
		slog.Info("opensearch search enabled", "url", config.SearchURL)
	}
	state.QuickSearch = service.NewQuickSearchService(store.NewQuickSearch(queries), state.Search)

	// Schedule dispatcher (element schedules): one pass every 30
	// seconds on the core scheduler, visible in the job status.
	if state.Schedules != nil {
		if err := scheduler.Register(jobs.CronJob{
			Name:   "core:schedule-dispatch",
			Bundle: "core",
			Every:  30 * time.Second,
			Run: func(ctx context.Context) error {
				runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				executed, err := state.Schedules.ExecuteDue(runCtx, 100)
				if err != nil {
					slog.Warn("schedule dispatcher failed", "error", err)
					return err
				}
				if executed > 0 {
					slog.Info("schedules executed", "count", executed)
				}
				return nil
			},
		}); err != nil {
			return fmt.Errorf("register schedule dispatch job: %w", err)
		}
	}
	// Newsletter dispatcher: drain the queue every 10 seconds while the
	// hourly limit allows (0 disables the dispatcher entirely).
	if state.NewsletterWorker != nil && config.NewsletterHourlyLimit > 0 {
		if err := scheduler.Register(jobs.CronJob{
			Name:   "core:newsletter-dispatch",
			Bundle: "core",
			Every:  10 * time.Second,
			Run: func(ctx context.Context) error {
				runCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
				defer cancel()
				sent, err := service.DrainNewsletterRound(runCtx, func(ctx context.Context) (bool, error) {
					return state.NewsletterWorker.ProcessOne(ctx, config.NewsletterHourlyLimit)
				})
				if err != nil {
					slog.Warn("newsletter dispatcher round failed", "error", err, "sent", sent)
					return err
				}
				if sent > 0 {
					slog.Info("newsletter deliveries sent", "count", sent)
				}
				return nil
			},
		}); err != nil {
			return fmt.Errorf("register newsletter dispatch job: %w", err)
		}
	}
	// Version cleanup: hourly cron job, advisory-locked; the first
	// run only reports (the marker inside decides).
	if state.Versions != nil {
		if err := scheduler.Register(jobs.CronJob{
			Name: "core:version-cleanup", Bundle: "core", Every: time.Hour,
			Run: func(ctx context.Context) error {
				runVersionCleanupOnce(ctx, state, queries)
				return nil
			},
		}); err != nil {
			return fmt.Errorf("register version cleanup job: %w", err)
		}
	}
	if state.FormLimits != nil {
		if err := scheduler.Register(jobs.CronJob{
			Name: "core:formlimit-cleanup", Bundle: "core", Every: time.Hour,
			Run: func(ctx context.Context) error {
				cleanupCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				defer cancel()
				if _, err := state.FormLimits.DeleteExpired(cleanupCtx); err != nil {
					slog.ErrorContext(ctx, "form rate limit cleanup failed", "error", err)
					return err
				}
				return nil
			},
		}); err != nil {
			return fmt.Errorf("register formlimit cleanup job: %w", err)
		}
		if err := scheduler.Register(jobs.CronJob{
			Name: "core:loginattempt-cleanup", Bundle: "core", Every: time.Hour,
			Run: func(ctx context.Context) error {
				cleanupCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				defer cancel()
				if _, err := state.Auth.DeleteExpiredLoginAttempts(cleanupCtx); err != nil {
					slog.ErrorContext(ctx, "login attempt cleanup failed", "error", err)
					return err
				}
				return nil
			},
		}); err != nil {
			return fmt.Errorf("register login attempt cleanup job: %w", err)
		}
	}

	root := http.NewServeMux()
	webRouter := web.Router(state, templates)
	pluginRegistrations := make([]admin.PluginRegistration, 0, len(bundles))
	bundlePermissions := make(map[string][]string, len(bundles))
	var bundleWorkers []bundle.Worker
	for _, bundleImpl := range bundles {
		manifest := bundleImpl.Manifest()
		bundlePermissions[manifest.Key] = manifest.Permissions
		navigation := pluginNavigation(manifest.Navigation)
		routes := make([]admin.PluginRoute, 0, len(manifest.Routes))
		for _, route := range manifest.Routes {
			routes = append(routes, admin.PluginRoute{Method: route.Method, Path: route.Path})
		}
		studioModule := manifest.StudioModule
		integrationJS := ""
		// Declarative integration (IntegrationProvider): unless the
		// bundle ships its own native module, the host serves the
		// generated one at the well-known path. A hand-written
		// module (if any) still wins — declarations only fill the
		// gap, they never override bundle code.
		if provider, ok := bundleImpl.(IntegrationProvider); ok && studioModule == "" {
			if err := provider.Integration().Validate(); err != nil {
				return fmt.Errorf("bundle %s integration: %w", manifest.Key, err)
			}
			studioModule = integrationModulePath
			integrationJS = StudioModuleJS(manifest.Key, provider.Integration())
		}
		pluginRegistrations = append(pluginRegistrations, admin.PluginRegistration{
			Key: manifest.Key, Name: manifest.Name, Version: manifest.Version,
			Description: manifest.Description, Navigation: navigation, Routes: routes,
			ClassKeys: manifest.ClassKeys, BrickKeys: manifest.BrickKeys,
			Permissions:   manifest.Permissions,
			StudioModule:  studioModule,
			IntegrationJS: integrationJS,
			Handler:       bundleImpl.AdminHandler(),
		})
		if provider, ok := bundleImpl.(bundle.WorkerProvider); ok {
			bundleWorkers = append(bundleWorkers, provider.Workers()...)
		}
		if provider, ok := bundleImpl.(bundle.CronJobProvider); ok {
			for _, cronJob := range provider.CronJobs() {
				name := cronJob.Name
				if !strings.HasPrefix(name, manifest.Key+":") {
					name = manifest.Key + ":" + name
				}
				if err := scheduler.Register(jobs.CronJob{
					Name: name, Bundle: manifest.Key, Every: cronJob.Every, DailyAt: cronJob.DailyAt, Run: cronJob.Run,
				}); err != nil {
					return fmt.Errorf("bundle %s cron job %s: %w", manifest.Key, cronJob.Name, err)
				}
			}
		}
		if provider, ok := bundleImpl.(bundle.PublicRouteProvider); ok {
			for _, route := range provider.PublicRoutes() {
				if route.Handler == nil || route.Path == "" {
					continue
				}
				root.Handle(publicRoutePattern(manifest.Key, route), publicMethodGuard(route.Method, route.Handler))
			}
		}
	}
	state.BundlePermissions = bundlePermissions
	adminRouter := admin.Router(state, templates, pluginRegistrations...)
	root.Handle("/admin", adminRouter)
	root.Handle("/admin/", adminRouter)
	root.Handle("/", webRouter)

	server := &http.Server{Addr: config.BindAddr, Handler: root}
	listener, err := net.Listen("tcp", config.BindAddr)
	if err != nil {
		return fmt.Errorf("binding %s: %w", config.BindAddr, err)
	}
	slog.Info("tonkago listening", "addr", config.BindAddr)

	scheduler.Start(ctx)
	defer scheduler.Stop()

	// Bundle workers run with the server context; shutdown stops them
	// after the HTTP server drained (graceful drain for in-flight work).
	for _, worker := range bundleWorkers {
		worker.Start(ctx)
	}

	shutdownCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-shutdownCtx.Done()
		timeout, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(timeout); err != nil {
			slog.Warn("graceful shutdown failed", "error", err)
		}
		stopBundleWorkers(bundleWorkers)
	}()

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serving: %w", err)
	}
	return nil
}

// publicRoutePattern builds the ServeMux pattern of one bundle public
// route ("/b/<key><path>").
func publicRoutePattern(bundleKey string, route bundle.PublicRoute) string {
	return "/b/" + bundleKey + route.Path
}

// publicMethodGuard enforces the declared method of a bundle public
// route (empty allows every method).
func publicMethodGuard(method string, handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if method != "" && !strings.EqualFold(r.Method, method) {
			w.Header().Set("Allow", strings.ToUpper(method))
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		handler.ServeHTTP(w, r)
	})
}

// stopBundleWorkers stops the bundle workers with a bounded context.
func stopBundleWorkers(workers []bundle.Worker) {
	if len(workers) == 0 {
		return
	}
	timeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, worker := range workers {
		if err := worker.Stop(timeout); err != nil {
			slog.Warn("bundle worker stop failed", "error", err)
		}
	}
}

// registerHooks adds host/bundle hook registrations to the registry
// (before by default, after with Observe); duplicate names abort the
// startup.
func registerHooks(registry *hooks.Registry, registrations []HookRegistration) error {
	for _, registration := range registrations {
		entry := hooks.Registration{Name: registration.Name, Hook: registration.Hook}
		var err error
		if registration.Observe {
			err = registry.RegisterAfter(entry)
		} else {
			err = registry.RegisterBefore(entry)
		}
		if err != nil {
			return fmt.Errorf("registering hook %s: %w", registration.Name, err)
		}
	}
	return nil
}

// versionCleanupLockID keys the advisory lock of the cleanup job
// (multi-instance: one instance cleans, the others skip the hour).
const versionCleanupLockID = 190305602

// runVersionCleanup executes the retention cleanup hourly (system
// settings). The first run after startup reports the candidates only;
// a marker then enables the deletion.
// runVersionCleanupOnce runs one advisory-locked cleanup pass; the
// core:version-cleanup cron job calls it hourly (first pass reports
// only, decided by the versions.cleanup_state marker).
func runVersionCleanupOnce(ctx context.Context, state *service.AppState, queries *sqlc.Queries) {
	if !state.Settings.BoolWithDefault(ctx, "versions.cleanup_enabled", true) {
		return
	}
	conn, err := state.Pool.Acquire(ctx)
	if err != nil {
		slog.Warn("version cleanup lock failed", "error", err)
		return
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", versionCleanupLockID).Scan(&locked); err != nil {
		slog.Warn("version cleanup lock failed", "error", err)
		return
	}
	if !locked {
		slog.Info("version cleanup skipped: another instance holds the lock")
		return
	}
	defer func() {
		if _, err := conn.Exec(ctx, "SELECT pg_advisory_unlock($1)", versionCleanupLockID); err != nil {
			slog.Warn("version cleanup unlock failed", "error", err)
		}
	}()

	// The first run reports the candidates without deleting anything.
	var firstRun bool
	if _, markerErr := queries.GetSetting(ctx, "versions.cleanup_state"); markerErr != nil {
		firstRun = true
	}
	if firstRun {
		report, cleanupErr := state.Versions.Cleanup(ctx, time.Now(), true)
		if cleanupErr != nil {
			slog.Warn("version cleanup report failed", "error", cleanupErr)
			return
		}
		slog.Info("version cleanup report (first run, nothing deleted)", "elements", report.ElementsScanned,
			"candidates", len(report.Deleted), "drafts", report.DraftsDeleted)
		if err := queries.UpsertSetting(ctx, sqlc.UpsertSettingParams{
			Key: "versions.cleanup_state", Value: []byte(`"reported"`),
		}); err != nil {
			slog.Warn("version cleanup marker failed", "error", err)
		}
		return
	}
	report, err := state.Versions.Cleanup(ctx, time.Now(), false)
	if err != nil {
		slog.Warn("version cleanup failed", "error", err)
		return
	}
	if report.VersionsDeleted > 0 || report.DraftsDeleted > 0 {
		slog.Info("version cleanup executed", "versions_deleted", report.VersionsDeleted,
			"drafts_deleted", report.DraftsDeleted, "elements", report.ElementsScanned)
	}
}

// The form-limit and login-attempt cleanups run as the
// core:formlimit-cleanup and core:loginattempt-cleanup cron jobs.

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

// wireSearch builds the search service (OpenSearch engine plus the
// element loaders) and subscribes it to the event hub so the index
// stays fresh without a full reindex.
func wireSearch(ctx context.Context, state *service.AppState, hub *events.Hub) *search.Service {
	engine := search.NewOpenSearch(state.Config.SearchURL)
	if err := engine.Ping(ctx); err != nil {
		slog.Warn("opensearch not reachable, search disabled", "error", err)
		return nil
	}
	adminAccess := core.UserAccess{IsAdmin: true}

	// documentLoader walks the document tree.
	documentLoader := func(ctx context.Context) ([]search.Element, error) {
		elements := []search.Element{}
		var walk func(parentID int64) error
		walk = func(parentID int64) error {
			children, err := state.Documents.ListChildren(ctx, adminAccess, parentID)
			if err != nil {
				return err
			}
			for _, document := range children {
				elements = append(elements, search.Element{
					Kind: search.KindDocument, ID: document.ID, Path: document.Path,
					Title: document.SeoTitle, Language: document.Language,
					Published: document.Published, UpdatedAt: document.UpdatedAt,
				})
				// Links hold no children (backend refuses moves under
				// them); every other type can nest.
				if document.Type != "link" {
					if err := walk(document.ID); err != nil {
						return err
					}
				}
			}
			return nil
		}
		roots, err := state.Documents.ListRoots(ctx, adminAccess)
		if err != nil {
			return nil, err
		}
		for _, document := range roots {
			elements = append(elements, search.Element{
				Kind: search.KindDocument, ID: document.ID, Path: document.Path,
				Title: document.SeoTitle, Language: document.Language,
				Published: document.Published, UpdatedAt: document.UpdatedAt,
			})
			if document.Type != "link" {
				if err := walk(document.ID); err != nil {
					return nil, err
				}
			}
		}
		return elements, nil
	}

	// objectLoader walks the object tree.
	objectLoader := func(ctx context.Context) ([]search.Element, error) {
		elements := []search.Element{}
		var walk func(parentID int64) error
		walk = func(parentID int64) error {
			children, err := state.Objects.ListChildren(ctx, adminAccess, parentID)
			if err != nil {
				return err
			}
			for _, object := range children {
				elements = append(elements, search.Element{
					Kind: search.KindObject, ID: object.ID, Path: object.Path,
					Title: object.Key, Published: object.Published, UpdatedAt: object.UpdatedAt,
				})
				if object.Type == "folder" {
					if err := walk(object.ID); err != nil {
						return err
					}
				}
			}
			return nil
		}
		roots, err := state.Objects.ListRoots(ctx, adminAccess)
		if err != nil {
			return nil, err
		}
		for _, object := range roots {
			elements = append(elements, search.Element{
				Kind: search.KindObject, ID: object.ID, Path: object.Path,
				Title: object.Key, Published: object.Published, UpdatedAt: object.UpdatedAt,
			})
			if object.Type == "folder" {
				if err := walk(object.ID); err != nil {
					return nil, err
				}
			}
		}
		return elements, nil
	}

	// assetLoader walks the asset tree.
	assetLoader := func(ctx context.Context) ([]search.Element, error) {
		elements := []search.Element{}
		var walk func(parentID int64) error
		walk = func(parentID int64) error {
			children, err := state.Assets.ListChildren(ctx, adminAccess, parentID)
			if err != nil {
				return err
			}
			for _, asset := range children {
				elements = append(elements, search.Element{
					Kind: search.KindAsset, ID: asset.ID, Path: asset.Path,
					Title: asset.Filename, Published: true, UpdatedAt: parseAssetTime(asset.UpdatedAt),
				})
				if asset.Type == "folder" {
					if err := walk(asset.ID); err != nil {
						return err
					}
				}
			}
			return nil
		}
		roots, err := state.Assets.ListRoots(ctx, adminAccess)
		if err != nil {
			return nil, err
		}
		for _, asset := range roots {
			elements = append(elements, search.Element{
				Kind: search.KindAsset, ID: asset.ID, Path: asset.Path,
				Title: asset.Filename, Published: true, UpdatedAt: parseAssetTime(asset.UpdatedAt),
			})
			if asset.Type == "folder" {
				if err := walk(asset.ID); err != nil {
					return nil, err
				}
			}
		}
		return elements, nil
	}

	searchService := search.NewService(engine, documentLoader, objectLoader, assetLoader)

	// Index on events: publishes/saves/moves update, deletes remove.
	subscription, eventStream := hub.Subscribe()
	go func() {
		defer hub.Unsubscribe(subscription)
		for event := range eventStream {
			if event.ID < 1 {
				continue
			}
			eventCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			switch {
			case strings.HasSuffix(event.Type, ".deleted"):
				if err := searchService.RemoveElement(eventCtx, event.Kind, event.ID); err != nil {
					slog.Warn("search remove failed", "kind", event.Kind, "id", event.ID, "error", err)
				}
			case strings.HasPrefix(event.Type, "document."),
				strings.HasPrefix(event.Type, "object."),
				strings.HasPrefix(event.Type, "asset."):
				if err := indexElement(eventCtx, searchService, state, event.Kind, event.ID); err != nil {
					slog.Warn("search index failed", "kind", event.Kind, "id", event.ID, "error", err)
				}
			}
			cancel()
		}
	}()
	return searchService
}

// indexElement loads one element (admin view) and stores its
// projection in the index.
func indexElement(ctx context.Context, searchService *search.Service, state *service.AppState, kind string, id int64) error {
	adminAccess := core.UserAccess{IsAdmin: true}
	switch kind {
	case search.KindDocument:
		document, err := state.Documents.Get(ctx, adminAccess, id)
		if err != nil {
			return err
		}
		if document == nil {
			return searchService.RemoveElement(ctx, kind, id)
		}
		return searchService.IndexElement(ctx, search.Element{
			Kind: search.KindDocument, ID: document.ID, Path: document.Path,
			Title: document.SeoTitle, Language: document.Language,
			Published: document.Published, UpdatedAt: document.UpdatedAt,
		})
	case search.KindObject:
		object, err := state.Objects.Get(ctx, adminAccess, id)
		if err != nil {
			return err
		}
		if object == nil {
			return searchService.RemoveElement(ctx, kind, id)
		}
		return searchService.IndexElement(ctx, search.Element{
			Kind: search.KindObject, ID: object.ID, Path: object.Path,
			Title: object.Key, Published: object.Published, UpdatedAt: object.UpdatedAt,
		})
	case search.KindAsset:
		asset, err := state.Assets.Get(ctx, adminAccess, id)
		if err != nil {
			return err
		}
		if asset == nil {
			return searchService.RemoveElement(ctx, kind, id)
		}
		return searchService.IndexElement(ctx, search.Element{
			Kind: search.KindAsset, ID: asset.ID, Path: asset.Path,
			Title: asset.Filename, Published: true, UpdatedAt: parseAssetTime(asset.UpdatedAt),
		})
	}
	return nil
}

// parseAssetTime parses the asset updated_at string (RFC3339; zero on
// failure).
func parseAssetTime(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

// restoreDocument recreates a document from a recycle bin payload at
// its original parent (root when the parent is gone).
func restoreDocument(ctx context.Context, state *service.AppState, payload string, userID int64) (string, error) {
	var document core.Document
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		return "", fmt.Errorf("document payload: %w", err)
	}
	adminAccess := core.UserAccess{IsAdmin: true}
	var parentID *int64
	if document.ParentID != nil {
		if _, err := state.Documents.DocumentPath(ctx, *document.ParentID); err == nil {
			parentID = document.ParentID
		}
	}
	created, err := state.Documents.Create(ctx, adminAccess, userID, core.NewDocument{
		SiteID:    document.SiteID,
		ParentID:  parentID,
		Key:       document.Key,
		Type:      document.Type,
		Template:  document.Template,
		Language:  document.Language,
		SortIndex: document.SortIndex,
	})
	if err != nil {
		return "", fmt.Errorf("restore document: %w", err)
	}
	// SEO/Nav settings are not part of NewDocument: restore them via
	// UpdateSettings.
	if document.SeoTitle != "" {
		document.ID = created.ID
		document.Path = created.Path
		if _, err := state.Documents.UpdateSettings(ctx, adminAccess, created.ID, document); err != nil {
			return created.Path, nil // content restored; settings best-effort
		}
	}
	return created.Path, nil
}

// restoreAsset recreates an asset (folder or file) from a bin payload;
// file content stays content-addressed in the storage (no GC yet), so
// the row simply points at the same key.
func restoreAsset(ctx context.Context, state *service.AppState, payload string, userID int64) (string, error) {
	var asset core.Asset
	if err := json.Unmarshal([]byte(payload), &asset); err != nil {
		return "", fmt.Errorf("asset payload: %w", err)
	}
	adminAccess := core.UserAccess{IsAdmin: true}
	var parentID *int64
	if asset.ParentID != nil {
		if _, err := state.Assets.Get(ctx, adminAccess, *asset.ParentID); err == nil {
			parentID = asset.ParentID
		}
	}
	if asset.Type == core.AssetTypeFolder {
		created, err := state.Assets.CreateFolder(ctx, adminAccess, userID, parentID, asset.Filename)
		if err != nil {
			return "", fmt.Errorf("restore asset folder: %w", err)
		}
		return created.Path, nil
	}
	created, err := state.Assets.RestoreFile(ctx, adminAccess.WithUserID(userID), parentID, asset)
	if err != nil {
		return "", fmt.Errorf("restore asset file: %w", err)
	}
	return created.Path, nil
}

// restoreObject recreates an object (folder or class instance) from a
// bin payload.
func restoreObject(ctx context.Context, state *service.AppState, payload string, userID int64) (string, error) {
	var object core.Object
	if err := json.Unmarshal([]byte(payload), &object); err != nil {
		return "", fmt.Errorf("object payload: %w", err)
	}
	adminAccess := core.UserAccess{IsAdmin: true}
	var parentID *int64
	if object.ParentID != nil {
		if _, err := state.Objects.Get(ctx, adminAccess, *object.ParentID); err == nil {
			parentID = object.ParentID
		}
	}
	if object.Type == "folder" {
		created, err := state.Objects.CreateFolder(ctx, adminAccess, userID, parentID, object.Key, object.SortIndex)
		if err != nil {
			return "", fmt.Errorf("restore object folder: %w", err)
		}
		return created.Path, nil
	}
	// Class instances: the payload carries the ClassID, the class name
	// resolves at restore time (the class definition may have changed).
	className := ""
	if object.ClassID != nil {
		class, err := state.Classes.Get(ctx, *object.ClassID)
		if err == nil && class != nil {
			className = class.Name
		}
	}
	if className == "" {
		return "", fmt.Errorf("%w: Klasse des Objekts nicht gefunden", core.ErrConflict)
	}
	var data map[string]any
	if len(object.Data) > 0 {
		if err := json.Unmarshal(object.Data, &data); err != nil {
			return "", fmt.Errorf("object data: %w", err)
		}
	}
	created, err := state.Objects.CreateObject(ctx, adminAccess, userID, parentID, object.Key, className, data, object.SortIndex)
	if err != nil {
		return "", fmt.Errorf("restore object: %w", err)
	}
	return created.Path, nil
}

// The element-schedule dispatcher runs as the core:schedule-dispatch
// cron job registered in serve (see jobs.Scheduler).

// usernameLookup resolves lock holder names for the studio (admin
// read; failures leave the name empty).
func usernameLookup(state *service.AppState) service.UserNameLookup {
	return service.UserNameLookupFunc(func(ctx context.Context, id int64) (string, error) {
		user, err := state.Users.Get(ctx, core.UserAccess{IsAdmin: true}, id)
		if err != nil || user == nil {
			return "", err
		}
		return user.Username, nil
	})
}

// oidcRedirectURL derives the OIDC callback from the same origin the
// passkey relying party uses (falls back to the bind address).
func oidcRedirectURL(origin, bindAddr string, secure bool) string {
	base := origin
	if base == "" {
		scheme := "http"
		if secure {
			scheme = "https"
		}
		base = scheme + "://" + bindAddr
	}
	return strings.TrimSuffix(base, "/") + "/admin/api/v1/auth/oidc/callback"
}

// collectBundleBricks returns the brick FSs of bundle brick
// providers, rooted at each bundle's bricks folder. They load before
// the project bricks directory, so a disk folder with the same key
// overrides the bundle brick.
func collectBundleBricks(bundles []Bundle) []fs.FS {
	sources := make([]fs.FS, 0, len(bundles))
	for _, bundleImpl := range bundles {
		provider, ok := bundleImpl.(bundle.BrickProvider)
		if !ok {
			continue
		}
		source := provider.Bricks()
		if source.FS == nil {
			continue
		}
		root := source.Root
		if root == "" {
			root = "."
		}
		sub, err := fs.Sub(source.FS, root)
		if err != nil {
			slog.Warn("bundle brick root invalid, skipped", "err", err)
			continue
		}
		sources = append(sources, sub)
	}
	return sources
}

// collectBundleCatalogs flattens the translation catalog rows of bundle
// translation providers.
func collectBundleCatalogs(bundles []Bundle) []core.Translation {
	rows := make([]core.Translation, 0)
	for _, bundleImpl := range bundles {
		provider, ok := bundleImpl.(bundle.TranslationProvider)
		if !ok {
			continue
		}
		for _, catalog := range provider.Translations() {
			for _, row := range catalog.Rows {
				rows = append(rows, core.Translation{
					Domain: catalog.Domain, Key: row.Key,
					Language: row.Language, Text: row.Text,
				})
			}
		}
	}
	return rows
}
