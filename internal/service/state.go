package service

import (
	"context"
	"io/fs"
	"net/http"
	"sync"

	"github.com/alexedwards/scs/v2"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TonkaGo/TonkaGoCore/internal/cache"
	"github.com/TonkaGo/TonkaGoCore/internal/editables"
	"github.com/TonkaGo/TonkaGoCore/internal/errorlog"
	"github.com/TonkaGo/TonkaGoCore/internal/eventbus"
	"github.com/TonkaGo/TonkaGoCore/internal/events"
	"github.com/TonkaGo/TonkaGoCore/internal/jobs"
	"github.com/TonkaGo/TonkaGoCore/internal/search"
	"github.com/TonkaGo/TonkaGoCore/internal/storage"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// AppState bundles everything handlers need. Dependencies are wired in
// cmd/tonkago; there is no mutable global state.
type AppState struct {
	DocumentWriteSlots  chan struct{}
	sessionGuard        sync.RWMutex
	DocumentControllers *site.Registry
	// BundleTemplates are the template sets of the bundles.
	BundleTemplates []fs.FS
	// StaticPages stores generated static document renderings;
	// nil disables static generation.
	StaticPages storage.Storage
	FormLimits  *store.FormRateLimits
	// Captcha finds the CAPTCHA of site forms.
	Captcha *CaptchaService
	// Maintenance locks websites for visitors.
	Maintenance *MaintenanceService
	// MaintenanceBypass tells whether a request comes from a signed-in user
	// who may see the locked website; nil locks it for everyone.
	MaintenanceBypass func(*http.Request, *core.Site) bool
	// NewsletterSubscriber supplies c.Newsletter of form and brick
	// requests (bundle.NewsletterProvider); nil without such a bundle.
	NewsletterSubscriber func(siteID int64) site.NewsletterSubscriber
	Config               Config
	Pool                 *pgxpool.Pool
	Auth                 *AuthService
	Sessions             *scs.SessionManager
	Classes              *ClassService
	Objects              *ObjectService
	Languages            *LanguageService
	// URLs is the shared URL builder (path()/url() equivalents for
	// templates, sitemap, cross-site redirects); nil in bare tests.
	URLs *URLService
	// Versions runs the retention cleanup (nil-safe job wiring).
	Versions *VersionService
	Users    *UserService
	Avatars  *AvatarService
	// ShareLinks opens previews and files without an account; nil in tests
	// without a database.
	ShareLinks *ShareLinkService
	// TranslationStatus lists open translations; nil in tests without a
	// database.
	TranslationStatus *TranslationStatusService
	Settings          *SettingsService
	Assets            *AssetService
	Documents         *DocumentService
	Thumbnails        *ThumbnailConfigService
	// ThumbnailJobs tracks asynchronous renders so callers can drain them
	// after the last request and before releasing the database or storage.
	ThumbnailJobs   sync.WaitGroup
	VideoThumbnails *VideoThumbnailService
	WysiwygStyles   []WysiwygStyle
	Bricks          *editables.Registry
	Editables       *editables.Registry
	// Events fans element and job events out to the studio (SSE); nil
	// in tests without a hub.
	Events *events.Hub
	// EventBus is the durable event bus (outbox event_log); nil-safe.
	EventBus *eventbus.Bus
	// ErrorLog lists warnings and errors of the server; nil-safe.
	ErrorLog *errorlog.Recorder
	// SiteEvents lets page controllers and public handlers emit bus
	// events (site.Context.Emit); nil disables them.
	SiteEvents func(ctx context.Context, name string, internal bool, data map[string]any) error
	// Cache holds the shared cache (memory or Redis); nil disables the
	// SSR output cache.
	Cache cache.Cache
	// Jobs runs asynchronous background jobs; nil in tests without a
	// manager.
	Jobs *jobs.Manager
	// Scheduler runs registered cron jobs (bundles, project code and
	// core dispatchers); nil in tests without wiring.
	Scheduler *jobs.Scheduler
	// BundlePermissions maps bundle keys to their manifest permission
	// list (schedule visibility for non-admins); nil in tests.
	BundlePermissions map[string][]string
	// BundleAnyPermissions maps bundle keys to their manifest
	// AnyPermissions (at least one needed besides BundlePermissions).
	BundleAnyPermissions map[string][]string
	// Search drives the element index (OpenSearch when configured);
	// nil disables the index and the global search falls back to SQL.
	Search *search.Service
	// QuickSearch serves the studio quick-search modal (index when
	// configured, SQL fallback otherwise); nil in tests without wiring.
	QuickSearch *QuickSearchService
	// ElementExtras serves the shared element extras (properties, tags,
	// notes); nil in tests without wiring.
	ElementExtras *ElementExtrasService
	// RecycleBin restores/purges deleted elements; nil in tests.
	RecycleBin *RecycleBinService
	// Dependencies computes requires/required-by edges; nil disables
	// the endpoint and the delete guard.
	Dependencies *DependenciesService
	// Roles administers role definitions; nil in tests.
	Roles *store.Roles
	// Notifications manages the per-user inbox; nil in tests.
	Notifications *NotificationsService
	// Workflows evaluates the configured place/transition definitions;
	// nil when the project defines none.
	Workflows *WorkflowService
	// Schedules plans and executes publish/unpublish actions
	// (background dispatcher); nil in tests without wiring.
	Schedules *ScheduleService
	// EditLocks holds the advisory edit locks; nil in tests without
	// wiring.
	EditLocks *EditLockService
	// FieldCollections administers the reusable field set definitions;
	// nil in tests without wiring.
	FieldCollections *FieldCollectionService
	// SelectOptions administers the named select option lists;
	// class fields reference them via options_provider.
	SelectOptions *SelectOptionService
	// WebsiteSettings are the typed, site-scoped editor values
	// (templates read them server-side via .Doc.Website).
	WebsiteSettings *WebsiteSettingsService
	// HeadContributors add markup to the <head> of public pages
	// ({{ .Doc.SeoHead }}); filled by bundles (HeadProvider).
	HeadContributors []core.HeadContributor
	// StaticRoutes holds the named routes (pattern → document); nil in tests.
	StaticRoutes *StaticRoutesService
	// BrickSubmits are the POST handlers of brick forms by brick key
	// (site.BrickController.Submit); nil when none is registered.
	BrickSubmits map[string]site.BrickSubmit
	// Dashboard builds the studio start page figures.
	Dashboard *DashboardService
	// Updates tells which installed parts have a newer version; nil when the
	// lookup is off.
	Updates *Updates
	// Installed lists the core, the studio and the bundles of this server.
	Installed []InstalledPart
	// ServerStats measures database, memory, processor and disk.
	ServerStats *ServerStatsService
	// GridPrefs keeps each user's table column layouts.
	GridPrefs *GridPrefsService
	// GridFilters keeps each user's saved grid filters.
	GridFilters *GridFiltersService
	// QuantityValues administers the editor-style unit definitions.
	QuantityValues *QuantityValueService
	// Mails sends email documents over SMTP and keeps the log; nil in
	// tests without wiring.
	Mails *MailService
	// Redirects resolves the public route aliases; nil in tests.
	Redirects *store.Redirects
	// TranslationCatalogs are the shipped catalog rows (core, bundles,
	// bricks) installed at startup; the translations API reinstalls
	// them on demand.
	TranslationCatalogs []core.Translation
	// Security owns second-factor state (email OTP, passkey
	// credentials, OIDC identity links); nil in tests without wiring.
	Security *SecurityService
	// Passkeys runs WebAuthn ceremonies; nil when unconfigured.
	Passkeys *PasskeyService
	// OIDC runs the OpenID Connect login flow; nil when unconfigured.
	OIDC *OIDCService
}

// NewAppState wires the state; bricks and editables default to empty
// registries when nil is passed (tests without extension folders).
func NewAppState(config Config, pool *pgxpool.Pool, auth *AuthService, sessions *scs.SessionManager, classes *ClassService, objects *ObjectService, languages *LanguageService, users *UserService, settings *SettingsService, assets *AssetService, documents *DocumentService, thumbnails *ThumbnailConfigService) *AppState {
	state := &AppState{
		DocumentWriteSlots: documentWriteSlots(pool),
		Config:             config, Pool: pool, Auth: auth, Sessions: sessions,
		Classes: classes, Objects: objects, Languages: languages, Users: users,
		Settings: settings, Assets: assets, Documents: documents, Thumbnails: thumbnails,
	}
	if pool != nil {
		state.ServerStats = NewServerStatsService(store.NewDashboard(pool), config.DataDir)
		state.Avatars = NewAvatarService(store.NewUsers(sqlc.New(pool)))
		state.TranslationStatus = &TranslationStatusService{Store: store.NewTranslationStatus(sqlc.New(pool)), Languages: languages}
		state.ShareLinks = &ShareLinkService{
			Store: store.NewShareLinks(sqlc.New(pool)), Limiter: NewLoginRateLimiter(sqlc.New(pool)),
			Documents: documents, Assets: assets, Users: auth, Secret: config.SessionSecret,
		}
	}
	// Video thumbnails need the asset lookup + binary store; wire them
	// when a pool is present (tests without a pool stay nil-safe).
	if pool != nil && assets != nil {
		state.VideoThumbnails = NewVideoThumbnailService(
			store.NewVideoThumbnailConfigs(sqlc.New(pool)),
			assets.binary,
			assets.assets,
			nil,
			config.DataDir,
		)
		assets.SetRenditionCleaner(state.VideoThumbnails)
	}
	state.Bricks, _ = editables.LoadAreaBricks("", nil)
	state.Editables, _ = editables.LoadEditables("")
	if settings != nil {
		state.Captcha = NewCaptchaService(config.Captcha, settings.store, config.SessionSecret)
		state.Maintenance = NewMaintenanceService(settings.store)
	}
	if pool != nil {
		state.FormLimits = store.NewFormRateLimits(sqlc.New(pool))
	}
	return state
}

// Reserve pool capacity for the service queries made while a document is locked.
func documentWriteSlots(pool *pgxpool.Pool) chan struct{} {
	if pool == nil {
		return nil
	}
	return make(chan struct{}, max(1, pool.Stat().MaxConns()/2))
}
