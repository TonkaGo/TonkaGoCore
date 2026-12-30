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

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/bootstrap"
	"github.com/TonkaGo/TonkaGoCore/internal/bundlehost"
	"github.com/TonkaGo/TonkaGoCore/internal/cache"
	"github.com/TonkaGo/TonkaGoCore/internal/cli"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/editables"
	"github.com/TonkaGo/TonkaGoCore/internal/errorlog"
	"github.com/TonkaGo/TonkaGoCore/internal/eventbus"
	"github.com/TonkaGo/TonkaGoCore/internal/events"
	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
	"github.com/TonkaGo/TonkaGoCore/internal/jobs"
	"github.com/TonkaGo/TonkaGoCore/internal/mail"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/semver"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/storage"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// version is overridable at build time with -ldflags.
var version = "1.0.0-rc.11"

// studioVersion reads the installed studio version from
// <distDir>/version.json (written by the studio build). It returns ""
// when the file is missing or unreadable — an older studio that does
// not write it, which the version check then simply skips.
func studioVersion(distDir string) string {
	if distDir == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(distDir, "version.json"))
	if err != nil {
		return ""
	}
	var meta struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(raw, &meta) != nil {
		return ""
	}
	return strings.TrimSpace(meta.Version)
}

// bundleVersionNotice returns a warning when the installed core or
// studio is older than the bundle declared it needs, else "". The
// checks fail open (semver.AtLeast): a bundle without a requirement, or
// an unknown installed version, never produces a notice.
func bundleVersionNotice(manifest BundleManifest, coreVersion, studioVer string) string {
	var parts []string
	if !semver.AtLeast(coreVersion, manifest.MinCore) {
		parts = append(parts, fmt.Sprintf("needs core %s (installed %s)", manifest.MinCore, coreVersion))
	}
	if studioVer != "" && !semver.AtLeast(studioVer, manifest.MinStudio) {
		parts = append(parts, fmt.Sprintf("needs studio %s (installed %s)", manifest.MinStudio, studioVer))
	}
	if len(parts) == 0 {
		return ""
	}
	return manifest.Name + " " + strings.Join(parts, "; ")
}

const helpText = `tonkago - self-hosted Go CMS

Usage:
  tonkago serve
  tonkago migrate [status|up|down|redo|apply]   (tonkago migrate help)
  tonkago version
  tonkago user create <username> <email> <display-name> [--admin]
  tonkago user reset-password <username>
  tonkago user list
  tonkago maintenance on|off|status|serve [--site <key>] [--until <time>]
  tonkago cache clear
  tonkago extensions reload
  tonkago translations install [--overwrite]
  tonkago assets cleanup-orphans [--apply]

Passwords are read from TONKAGO_USER_PASSWORD, never from arguments.`

func Run(args []string, stdout io.Writer, options ...RunOption) error {
	runConfig := &runOptions{}
	for _, option := range options {
		option(runConfig)
	}
	if len(runConfig.errs) > 0 {
		return errors.Join(runConfig.errs...)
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
		pageControllers, err := mergePageControllers(runConfig.bundles, runConfig.controllers)
		if err != nil {
			return err
		}
		controllers, err := site.NewRegistry(pageControllers)
		if err != nil {
			return err
		}
		return serve(context.Background(), controllers, runConfig.brickControllers, runConfig.hooks, runConfig.eventSubscriptions, runConfig.templateFuncs, runConfig.scheduler, runConfig.translations, runConfig.bundles...)
	case "migrate":
		return cli.Migrate(context.Background(), args[1:], stdout, func() []store.MigrationSet { return migrationSets(runConfig.bundles) })
	case "user":
		return cli.User(context.Background(), args[1:], stdout)
	case "maintenance":
		if len(args) > 1 && args[1] == "serve" {
			return serveMaintenance(context.Background(), runConfig.bundles, runConfig.templateFuncs)
		}
		return cli.Maintenance(context.Background(), args[1:], stdout)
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
	case "extensions":
		if len(args) > 1 && args[1] == "reload" {
			return extensionsReload(context.Background(), stdout, runConfig.bundles)
		}
		return fmt.Errorf("unknown command: %s\n\n%s", command, helpText)
	case "translations":
		if len(args) > 1 && args[1] == "install" {
			return translationsInstall(context.Background(), args[2:], runConfig.bundles, runConfig.translations, stdout)
		}
		return fmt.Errorf("unknown command: %s\n\n%s", command, helpText)
	case "references":
		if len(args) > 1 && args[1] == "migrate" {
			return referencesMigrate(context.Background(), stdout)
		}
		return fmt.Errorf("unknown command: %s\n\n%s", command, helpText)
	default:
		return fmt.Errorf("unknown command: %s\n\n%s", command, helpText)
	}
}

// extensionsReload validates the brick and editable definitions on
// disk (the same loads serve and the /extensions/reload endpoint
// run) and reports the counts — a deploy-time check that the
// manifests parse, without starting the server.
func extensionsReload(_ context.Context, stdout io.Writer, bundles []Bundle) error {
	config, err := service.LoadConfig()
	if err != nil {
		return err
	}
	bricks, err := editables.LoadAreaBricks(config.BricksDir, collectBundleBricks(bundles)...)
	if err != nil {
		return err
	}
	editableRegistry, err := editables.LoadEditables(config.EditablesDir)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "extensions reloaded: %d bricks, %d editables\n", len(bricks.Types()), len(editableRegistry.Types()))
	return nil
}

// cacheClear empties the cache; with Redis configured the shared cache
// is flushed (only tonkago-prefixed keys), the in-process memory cache
// resets with the next server restart.
// referencesMigrate is the one-time rewrite of stored internal links
// (/document/<id>, /_tonkago/document/<id>, /asset/<id> and their
// rich-text anchors) into the canonical reference form with current
// URLs, then it clears the page cache that carries the old URLs.
func referencesMigrate(ctx context.Context, stdout io.Writer) error {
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
	documents := service.NewDocumentService(store.NewDocuments(pool, queries), store.NewVersions(queries))
	changed, err := documents.MigrateReferences(ctx)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "references: %d document scopes rewritten\n", changed)
	return cacheClear(ctx, stdout)
}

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

	expired, err := service.ExpiredUploads(ctx, dataDir)
	if err != nil {
		return err
	}
	for _, temp := range expired {
		orphans = append(orphans, orphan{path: filepath.Join(dataDir, temp.Path), size: temp.Size, group: temp.Group})
	}
	groups := []string{"storage-blobs", "video-renditions", "thumbs-of-deleted-assets", "chunk-sessions", "assemble-temps"}
	mode := "dry run (nothing deleted, run with --apply)"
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
			_, _ = fmt.Fprintf(stdout, "  ... and %d more\n", len(orphans)-shown)
			break
		}
		_, _ = fmt.Fprintf(stdout, "  %s (%s, %d bytes)\n", entry.path, entry.group, entry.size)
		shown++
	}
	if !apply {
		_, _ = fmt.Fprintln(stdout, "Dry run: nothing deleted. With --apply the files listed above are removed.")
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
// studio texts, bundle and project catalogs, brick manifest texts) into the
// database. Missing keys only unless --overwrite is given; the serve
// process no longer touches translations on startup.
func translationsInstall(ctx context.Context, args []string, bundles []Bundle, projectTranslations []core.Translation, stdout io.Writer) error {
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
	catalogRows = append(catalogRows, projectTranslations...)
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

func serve(ctx context.Context, controllers *site.Registry, projectBricks map[string]site.BrickController, hookRegistrations []HookRegistration, eventSubscriptions []EventSubscription, templateFuncs template.FuncMap, scheduler *jobs.Scheduler, projectTranslations []core.Translation, bundles ...Bundle) error {
	config, err := service.LoadConfig()
	if err != nil {
		return err
	}
	errorLog := errorlog.New()
	if err := initLogging(config.LogFilter, errorLog.Handler()); err != nil {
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
	autoMigrate := !strings.EqualFold(strings.TrimSpace(os.Getenv("TONKAGO_AUTO_MIGRATE")), "false")
	for _, b := range bundles {
		if url, ok := os.LookupEnv(bundleDatabaseEnv(b.Manifest().Key)); ok && (autoMigrate || strings.TrimSpace(url) == "") {
			return fmt.Errorf("bundle %s requires a database URL and explicit migrations", b.Manifest().Key)
		}
	}
	if !autoMigrate {
		slog.Warn("automatic migrations disabled (TONKAGO_AUTO_MIGRATE=false): run `tonkago migrate` before starting a new version")
	}
	if autoMigrate {
		if err := store.Migrate(ctx, config.DatabaseURL, MigrationsFS); err != nil {
			return fmt.Errorf("applying migrations: %w", err)
		}
	}
	// Bundle migrations run after the core set (a bundle can build on
	// core tables), each with its own version table so versions never
	// collide with the core or another bundle.
	for _, bundleImpl := range bundles {
		if !autoMigrate {
			break
		}
		provider, ok := bundleImpl.(bundle.MigrationProvider)
		if !ok {
			continue
		}
		if err := store.MigrateBundle(ctx, config.DatabaseURL, bundleImpl.Manifest().Key, provider.Migrations()); err != nil {
			return fmt.Errorf("applying bundle migrations (%s): %w", bundleImpl.Manifest().Key, err)
		}
	}

	bundleTemplates := collectBundleTemplates(bundles)
	themes := render.NewThemeResolver(bundleTemplates, config.ThemesDir, render.WithFuncs(templateFuncs))
	if _, err := themes.Default(); err != nil {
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
	brickControllers, err := collectBrickControllers(projectBricks, bundles)
	if err != nil {
		return err
	}
	brickActions := map[string]site.BrickAction{}
	brickSubmits := map[string]site.BrickSubmit{}
	for key, controller := range brickControllers {
		if controller.Action != nil {
			brickActions[key] = controller.Action
		}
		if controller.Submit != nil {
			brickSubmits[key] = controller.Submit
		}
	}
	if len(brickActions) > 0 {
		adapted := make(map[string]editables.BrickAction, len(brickActions))
		for key, action := range brickActions {
			adapted[key] = func(ctx context.Context, brickType string, data map[string]any, editmode bool, translate func(string, ...any) (string, error)) (map[string]any, error) {
				return action(&site.BrickContext{Tree: render.BrickTrees(ctx), Language: render.BrickLanguage(ctx), Translate: translate, Context: ctx, Type: brickType, Data: data, Editmode: editmode, Response: render.BrickResponse(ctx)})
			}
		}
		bricksRegistry.SetActions(adapted)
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
	objects.SetActiveLanguages(languages)
	users := service.NewUserService(store.NewUsers(queries), store.NewAccess(queries))
	settings := service.NewSettingsService(store.NewSettings(queries))
	settings.UseStudioStyles(config.StudioStyles)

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
	// Event bus: after-events of the hooks go to the outbox (event_log)
	// and are delivered durably to the subscriptions (docs/events.md).
	bus := eventbus.New(pool)
	defer errorLog.Start(pool)()
	elementHooks := bundlehost.NewEventHooks(hookRegistry, bus)
	documents.SetHooks(elementHooks)
	objects.SetHooks(elementHooks)
	assets.SetHooks(elementHooks)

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
			return &service.ValidationError{Message: "Relation property expects an element ID.", Fields: map[string][]string{"data": {data}}}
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
			// A page may show the files of the folder.
			if exists {
				if err := assets.RequireVisibleFolder(ctx, access, *asset); err != nil {
					return err
				}
			}
		case core.ElementKindObject:
			object, err := objects.Get(ctx, access, id)
			exists = err == nil && object != nil
		}
		if !exists {
			return &service.ValidationError{Message: "Target element does not exist.", Fields: map[string][]string{"data": {data}}}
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
	publish := func(event events.Event) {
		hub.Publish(event)
		hubToBus(ctx, bus, event)
	}
	objects.SetEmitter(publish)
	documents.SetEmitter(publish)
	assets.SetEmitter(publish)

	// Shared cache: Redis when configured, in-process memory otherwise.
	var appCache cache.Cache
	if config.CacheURL != "" {
		redisCache, cacheErr := cache.NewRedis(ctx, config.CacheURL, "tonkago:")
		if cacheErr != nil {
			return fmt.Errorf("cache: %w", cacheErr)
		}
		appCache = redisCache
		slog.Info("redis cache connected")
	} else {
		appCache = cache.NewMemory()
	}
	defer func() { _ = appCache.Close() }()

	// Public HTML is validated against transactional dependency markers.
	jobManager := jobs.NewManager(publish)
	defer jobManager.Close()

	thumbnails := service.NewThumbnailConfigService(store.NewThumbnailConfigs(queries))
	thumbnails.SetWatermarkAssets(assets)
	documents.SetBrickThumbnails(thumbnails)

	// Shipped catalog rows stay available for the studio translations
	// API; installation runs through `tonkago translations install` and
	// the API endpoint.
	catalogRows, err := StudioCatalogs()
	if err != nil {
		return fmt.Errorf("loading translation catalogs: %w", err)
	}
	catalogRows = append(catalogRows, collectBundleCatalogs(bundles)...)
	catalogRows = append(catalogRows, projectTranslations...)
	brickRows, err := service.BrickTranslationRows(bricksRegistry.Types())
	if err != nil {
		return fmt.Errorf("building brick translation rows: %w", err)
	}
	catalogRows = append(catalogRows, brickRows...)

	state := service.NewAppState(config, pool, auth, sessions, classes, objects, languages, users, settings, assets, documents, thumbnails)
	state.DocumentControllers = controllers
	state.BundleTemplates = bundleTemplates
	documents.SetControllerKeyValidator(controllers)
	state.StaticPages = binaryStore
	state.WysiwygStyles = wysiwygStyles
	state.Bricks = bricksRegistry
	state.Editables = editablesRegistry
	state.Events = hub
	state.EventBus = bus
	state.ErrorLog = errorLog
	state.SiteEvents = siteEmitter(bus)
	state.Cache = appCache
	state.Jobs = jobManager
	if scheduler == nil {
		scheduler = jobs.NewScheduler()
	}
	scheduler.SetFailureHook(func(job, bundleName string, err error) {
		_ = bus.Emit(ctx, eventbus.Event{Name: "job.failed", Data: map[string]any{"job": job, "bundle": bundleName, "error": "Job failed."}})
	})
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
			RedirectURL:   bootstrap.OIDCRedirectURL(config.WebAuthnRPOrigin, config.BindAddr, config.CookieSecure),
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
	documents.EnableRecycleBin()
	objects.SetRecycleBin(func(ctx context.Context, entry core.NewRecycleBinEntry) { _, _ = recycleStore.Insert(ctx, entry) })
	assets.SetRecycleBin(func(ctx context.Context, entry core.NewRecycleBinEntry) { _, _ = recycleStore.Insert(ctx, entry) })
	state.RecycleBin = service.NewRecycleBinService(recycleStore, bootstrap.Restorers(state))
	dependencies := store.NewDependencies(queries, store.NewDocuments(pool, queries), assetVersions, store.NewObjects(pool, queries))
	dependencies.SetBrickTypes(bricksRegistry)
	state.Dependencies = service.NewDependenciesService(dependencies)
	state.Dependencies.SetObjectService(objects)
	state.Dependencies.SetTreeServices(documents, assets)
	state.Roles = store.NewRoles(pool, queries)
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
	state.WebsiteSettings = service.NewWebsiteSettingsService(store.NewWebsiteSettings(queries))
	state.WebsiteSettings.SetLanguageCheck(languages.IsActive)
	state.GridPrefs = service.NewGridPrefsService(store.NewUserGridPrefs(queries))
	state.GridFilters = service.NewGridFiltersService(store.NewUserGridFilters(queries))
	state.Dashboard = service.NewDashboardService(store.NewDashboard(pool))
	state.StaticRoutes = service.NewStaticRoutesService(store.NewStaticRoutes(pool))
	state.BrickSubmits = brickSubmits
	state.StaticRoutes.SetDocumentLookup(documents.DocumentPath)
	// URL building (path()/url() template equivalents, sitemap,
	// cross-site redirects): one source for scheme and domain rules.
	state.URLs = service.NewURLService(
		func(ctx context.Context, documentID int64) (*core.Site, string, error) {
			document, err := documents.Get(ctx, core.UserAccess{IsAdmin: true}, documentID)
			if err != nil {
				return nil, "", err
			}
			if document == nil {
				return nil, "", core.ErrNotFound
			}
			site, address, _, err := documents.AddressOf(ctx, document)
			return site, address, err
		},
		func(ctx context.Context, siteID int64) (*core.Site, error) {
			return documentStore.GetSite(ctx, siteID)
		},
	)
	state.URLs.SetScheme(config.PublicScheme)
	state.Schedules = service.NewScheduleService(store.NewSchedules(queries), documents, objects, store.NewAccess(queries))
	// Field collections: definitions plus the deep validation lookup of
	// the object service.
	fieldCollections := service.NewFieldCollectionService(store.NewFieldCollections(queries))
	state.SelectOptions = service.NewSelectOptionService(store.NewSelectOptions(queries))
	state.SelectOptions.SetClassLister(store.NewObjectClasses(queries))
	state.SelectOptions.SetObjectLister(state.Objects)
	state.QuantityValues = service.NewQuantityValueService(store.NewQuantityValues(queries))
	state.FieldCollections = fieldCollections
	objects.SetCollectionStore(store.NewFieldCollections(queries))
	objects.SetSelectOptions(state.SelectOptions)
	objects.EnableInheritanceWrites()
	// Mail sending: SMTP config from the environment, the log in the
	// database, the body rendered through the site email theme.
	state.Mails = service.NewMailService(config, mail.NewSender(), store.NewEmailLogs(queries),
		func(ctx context.Context, document *core.Document, editables []core.DocumentEditable, bodyHTML string, data map[string]any) (string, error) {
			siteKey, siteErr := state.Documents.SiteKey(ctx, document.SiteID)
			if siteErr != nil {
				return "", siteErr
			}
			templates, themeErr := themes.Engine(siteKey)
			if themeErr != nil {
				return "", themeErr
			}
			// Mails show the original files; those of data objects get
			// a signed address like on a page.
			signLink := service.AssetLinkSigner(ctx, state.Assets, config.SessionSecret)
			assetLink := func(id, _ string) string {
				assetID, _ := strconv.ParseInt(id, 10, 64)
				return signLink("/asset/"+id, service.AssetLinkContent, assetID)
			}
			view := render.NewDocumentView(ctx, editables, state.Bricks, state.Editables, assetLink, false, state.Objects)
			usesEmailView := strings.HasPrefix(document.Template, "site/emails/")
			if usesEmailView || state.DocumentControllers.HasPageController(siteKey, document.Template, document.Controller) {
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
			}
			controllerEditables, controllerBricks := service.ControllerEditableData(editables)
			content := service.NewPageContent(state.Objects, state.Assets, state.Documents, state.Dependencies, document.Language).ReadOnly()
			controllerData, controllerErr := state.DocumentControllers.ExecuteResolved(ctx, siteKey, document.Template, document.Controller, site.DocumentRequest{
				Translate:  view.Translation().Translate,
				DocumentID: document.ID, Path: document.Path, Language: document.Language, SiteKey: siteKey,
				Params:  data,
				Objects: content.Objects, Assets: content.Assets, Documents: content.Documents,
				Editables: controllerEditables, Bricks: controllerBricks, AssetLink: assetLink,
			})
			if controllerErr != nil {
				return "", controllerErr
			}
			if usesEmailView {
				view.SetAssetLookup(func(ctx context.Context, id int64) (*core.Asset, error) {
					if state.Assets == nil {
						return nil, fmt.Errorf("asset service unavailable")
					}
					return state.Assets.Get(ctx, core.UserAccess{IsAdmin: true}, id)
				})
				view.SetAssetFolderImages(func(ctx context.Context, id int64) ([]int64, error) {
					// Recipients can only load publicly referenced files;
					// others must not appear in the mail either.
					return state.Assets.PublicFolderImages(ctx, id)
				})
				view.SetAssetFolderAssets(func(ctx context.Context, id int64, recursive bool, kind string) ([]core.Asset, error) {
					if state.Assets == nil {
						return nil, fmt.Errorf("asset service unavailable")
					}
					return state.Assets.PublicFolderAssets(ctx, id, recursive, kind)
				})
				return templates.RenderEmail(document.Template, map[string]any{
					"Document": map[string]any{
						"ID": document.ID, "Path": document.Path, "Title": document.SeoTitle,
						"NavName": document.NavName, "Published": document.Published,
						"Language": document.Language,
					},
					"Subject":    document.EmailSubject,
					"Data":       data,
					"SiteName":   state.Settings.ValueOf(ctx, "site_name"),
					"Controller": controllerData,
					"Doc":        view,
				})
			}
			output, err := templates.Render("site/email.html", map[string]any{
				"Subject":    document.EmailSubject,
				"Body":       template.HTML(bodyHTML),
				"SiteName":   state.Settings.ValueOf(ctx, "site_name"),
				"Controller": controllerData,
			})
			if errors.Is(err, render.ErrTemplateMissing) {
				slog.WarnContext(ctx, "legacy email template missing; using default wrapper")
				return fmt.Sprintf("<html><body><h1>%s</h1>\n%s\n</body></html>", template.HTMLEscapeString(document.EmailSubject), bodyHTML), nil
			}
			if err == nil {
				output = render.MaybeConvertInky(output)
			}
			return output, err
		}, documents)
	// Debug mail redirect: an explicit ENV value always wins; the
	// studio setting applies when no ENV redirect is set.
	envDebugTo := config.MailDebugTo
	state.Mails.SetMailSite(documentStore.GetSite)
	state.Mails.SetDocumentSite(documents.SiteOfDocument)
	state.Mails.SetSiteSender(func(ctx context.Context, siteID int64) (string, error) {
		mailSite, err := documentStore.GetSite(ctx, siteID)
		if err != nil || mailSite == nil {
			return "", err
		}
		return mailSite.MailFrom, nil
	})
	state.Mails.SetLogRetention(func(ctx context.Context) service.MailLogRetention {
		resolve := func(setting string) int {
			if override, ok := envVersionOverrides[setting]; ok {
				return override
			}
			value, _ := state.Settings.IntOf(ctx, setting)
			return value
		}
		return service.MailLogRetention{Keep: resolve("versions.keep_steps_emails"), Days: resolve("versions.keep_days_emails")}
	})
	state.Mails.SetEvents(func(ctx context.Context, name string, data map[string]any) {
		_ = bus.Emit(ctx, eventbus.Event{Name: name, Data: data})
	})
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

	// Bundle host: the public service surface bundles may call. Injected
	// into HostAware bundles before any handler runs.
	host := bundlehost.New(state, userStore, store.NewObjectQuery(queries), render.WithFuncs(templateFuncs), func() error {
		themes.Reload()
		if _, err := themes.Default(); err != nil {
			return err
		}
		if state.Bricks == nil {
			return nil
		}
		return state.Bricks.Reload(config.BricksDir)
	})
	host.SetActionHooks(hookRegistry)
	for _, bundleImpl := range bundles {
		if aware, ok := bundleImpl.(bundle.HostAware); ok {
			key := bundleImpl.Manifest().Key
			bound := host.ForBundle(key)
			if url, ok := os.LookupEnv(bundleDatabaseEnv(key)); ok {
				db, err := store.Connect(ctx, url, 4)
				if err != nil {
					return fmt.Errorf("invalid database configuration for bundle %s", key)
				}
				defer db.Close()
				if db.Ping(ctx) != nil {
					return fmt.Errorf("cannot connect to database for bundle %s", key)
				}
				bound.SetDatabase(db)
			}
			aware.BindHost(bound)
		}
		if provider, ok := bundleImpl.(bundle.NewsletterProvider); ok && state.NewsletterSubscriber == nil {
			state.NewsletterSubscriber = provider.NewsletterSubscriber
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
	state.EditLocks = service.NewEditLockService(store.NewEditLocks(queries), bootstrap.UsernameLookup(state), elementPathLoader)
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
	documents.SetWorkflowCleanup(state.Workflows.CleanupElement)
	objects.SetWorkflowCleanup(state.Workflows.CleanupElement)
	assets.SetWorkflowCleanup(state.Workflows.CleanupElement)

	// Element search (OpenSearch when configured): the event wiring
	// keeps the index fresh, /search/reindex reloads everything as a
	// background job.
	if config.SearchURL != "" {
		state.Search = bootstrap.WireSearch(ctx, state, bus)
		slog.Info("opensearch search enabled")
	}
	state.QuickSearch = service.NewQuickSearchService(store.NewQuickSearch(queries), state.Search)

	root := http.NewServeMux()
	state.MaintenanceBypass = admin.MaintenanceBypass(state)
	webRouter := web.Router(state, themes)
	pluginRegistrations := make([]admin.PluginRegistration, 0, len(bundles))
	installedStudio := studioVersion(config.AdminDistDir)
	bundlePermissions := make(map[string][]string, len(bundles))
	bundleAnyPermissions := make(map[string][]string, len(bundles))
	var bundleWorkers []bundle.Worker
	var headContributors []core.HeadContributor
	var widgetSources []core.DashboardWidgetSource
	for _, bundleImpl := range bundles {
		manifest := bundleImpl.Manifest()
		bundlePermissions[manifest.Key] = manifest.Permissions
		bundleAnyPermissions[manifest.Key] = manifest.AnyPermissions
		navigation := pluginNavigation(manifest.Navigation)
		routes := make([]admin.PluginRoute, 0, len(manifest.Routes))
		for _, route := range manifest.Routes {
			routes = append(routes, admin.PluginRoute{Method: route.Method, Path: route.Path})
		}
		studioModule := manifest.StudioModule
		translate := labelTranslator(bundleImpl)
		var integrationJS func(core.UserAccess, func(string) string) string
		var richTextEndpoints []string
		if provider, ok := bundleImpl.(IntegrationProvider); ok {
			for _, action := range provider.Integration().WysiwygActions {
				richTextEndpoints = append(richTextEndpoints, action.ActionEndpoint)
			}
		}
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
			key, integration := manifest.Key, provider.Integration()
			integrationJS = func(access core.UserAccess, translateText func(string) string) string {
				own := integration.ForUser(access.HasPermission)
				own = own.Translate(translateText)
				return StudioModuleJS(key, own)
			}
		}
		var navigationVisible func(context.Context, string) bool
		if filter, ok := bundleImpl.(bundle.NavigationFilter); ok {
			navigationVisible = filter.NavigationVisible
		}
		versionNotice := bundleVersionNotice(manifest, version, installedStudio)
		if versionNotice != "" {
			slog.Warn("bundle version requirement not met", "bundle", manifest.Key, "notice", versionNotice)
		}
		pluginRegistrations = append(pluginRegistrations, admin.PluginRegistration{
			NavigationVisible: navigationVisible,
			VersionNotice:     versionNotice,
			Key:               manifest.Key, Name: manifest.Name, Version: manifest.Version,
			Description: manifest.Description, Navigation: navigation, Routes: routes,
			ClassKeys: manifest.ClassKeys, BrickKeys: manifest.BrickKeys,
			Permissions:       manifest.Permissions,
			AnyPermissions:    manifest.AnyPermissions,
			PermissionGroup:   manifest.PermissionGroup,
			PermissionCatalog: pluginPermissionCatalog(manifest.PermissionCatalog),
			StudioModule:      studioModule,
			IntegrationJS:     integrationJS,
			Translate:         translate,
			Handler:           bundleImpl.AdminHandler(),

			RichTextEndpoints: richTextEndpoints,
		})
		if provider, ok := bundleImpl.(bundle.WorkerProvider); ok {
			bundleWorkers = append(bundleWorkers, provider.Workers()...)
		}
		if provider, ok := bundleImpl.(HeadProvider); ok {
			headContributors = append(headContributors, provider.HeadHTML)
		}
		if provider, ok := bundleImpl.(DashboardProvider); ok {
			widgetSources = append(widgetSources, provider.DashboardWidgets)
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
				handler := publicMethodGuard(route.Method, route.Handler)
				root.Handle(publicRoutePattern(manifest.Key, route), handler)
				for _, alias := range route.Aliases {
					if !strings.HasPrefix(alias, "/_tonkago/"+manifest.Key+"/") {
						return fmt.Errorf("bundle %s: public route alias %s must start with /_tonkago/%s/", manifest.Key, alias, manifest.Key)
					}
					root.Handle(alias, handler)
				}
			}
		}
	}
	state.BundlePermissions = bundlePermissions
	state.BundleAnyPermissions = bundleAnyPermissions
	state.HeadContributors = headContributors
	state.Dashboard.SetWidgetSources(widgetSources)
	adminRouter := admin.Router(state, themes, pluginRegistrations...)
	root.Handle("/admin", adminRouter)
	root.Handle("/admin/", adminRouter)
	root.Handle(admin.SharePrefix, admin.ShareRouter(state, themes))
	root.Handle("/", webRouter)

	// Header/idle timeouts bound slow-connection (Slowloris) abuse.
	// No global ReadTimeout/WriteTimeout: chunked uploads stream
	// long bodies and the SSE event stream must stay open.
	server := &http.Server{
		Addr:              config.BindAddr,
		Handler:           root,
		ErrorLog:          bootstrap.HTTPErrorLog(slog.Default()),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	listener, err := net.Listen("tcp", config.BindAddr)
	if err != nil {
		return fmt.Errorf("binding %s: %w", config.BindAddr, err)
	}
	if len(config.TrustedProxies) == 0 {
		slog.Warn("TONKAGO_TRUSTED_PROXIES is empty: client IPs behind a reverse proxy all appear as the proxy address (login throttling and form rate limits then apply per proxy, not per client); set TONKAGO_TRUSTED_PROXIES to the proxy CIDRs when serving behind one")
	}
	slog.Info("tonkago listening", "addr", config.BindAddr)

	if err := bootstrap.RegisterCoreJobs(scheduler, state, queries); err != nil {
		return err
	}
	leader := store.AcquireCronLeader(ctx, state.Pool)
	scheduler.SetLeaderProbe(leader.Probe)
	defer leader.Release()
	scheduler.Start(ctx)
	defer scheduler.Stop()

	// Bundle workers run with the server context; shutdown stops them
	// after the HTTP server drained (graceful drain for in-flight work).
	for _, worker := range bundleWorkers {
		worker.Start(ctx)
	}

	// Event bus delivery: project and bundle subscriptions (search was
	// subscribed above) receive the outbox events in order.
	if err := subscribeAll(bus, eventSubscriptions, bundles); err != nil {
		return err
	}
	go bus.Run(ctx)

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

func initLogging(filter string, more ...slog.Handler) error {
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
	slog.SetDefault(bootstrap.ServerLogger(os.Stdout, level, more...))
	return nil
}

func bundleDatabaseEnv(key string) string {
	return "TONKAGO_BUNDLE_" + strings.ToUpper(strings.ReplaceAll(key, "-", "_")) + "_DATABASE_URL"
}
