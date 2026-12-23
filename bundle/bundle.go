// Package bundle is the public SDK for compiled TonkaGo bundles
// (ARCHITECTURE.md §Erweiterbarkeit): the host interface injected at
// startup, the access and object types of the object API, and the
// optional lifecycle extension points (workers, public routes,
// migrations, bricks). Bundles register through tonkago.WithBundle.
package bundle

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/jobs"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// StudioStylesheet is the studio design for bundle pages (plugin
// iframes): link it in the page head and put class="plugin-page" on
// <body> (docs/bundles.md, "Bundle-Seiten im Studio-Design").
const StudioStylesheet = "/admin/plugin-ui.css"

// Element kinds for Can (same values as the tree APIs).
const (
	KindDocument = "document"
	KindObject   = "object"
	KindAsset    = "asset"
)

// Path rights for Can (same values as the studio roles).
const (
	RightList    = "list"
	RightView    = "view"
	RightCreate  = "create"
	RightSave    = "save"
	RightPublish = "publish"
	RightRename  = "rename"
	RightDelete  = "delete"
)

// Access is the caller identity of a host call. It is opaque: a bundle
// cannot construct one with rights, it receives it from the host:
//
//   - AccessFromRequest(r) inside an admin handler (the logged-in
//     studio user with roles, workspaces and class whitelist),
//   - UserAccess(ctx, id) for background work on behalf of a user
//     (e.g. an automation runs with the rights of its owner),
//   - SystemAccess(reason) for genuine system work (cron imports);
//     every system write is logged with the reason.
//
// The zero value Access{} grants nothing. Methods: UserID, IsAdmin,
// IsSystem, Reason, Valid, Has(permission).
type Access = bundleaccess.Access

// ErrNoAccess is returned by AccessFromRequest outside an
// authenticated admin request.
var ErrNoAccess = errors.New("bundle: no authenticated studio user on this request")

// Object is the public shape of one object.
type Object struct {
	ID        int64
	Key       string
	Path      string
	ClassKey  string
	Published bool
	Data      map[string]any
}

// ObjectFilter selects the objects of a listing.
type ObjectFilter struct {
	ClassKey  string
	ParentID  *int64
	Query     string
	Published *bool
	// CreatedSince keeps only objects created after the time (zero =
	// no limit); the listing is then ordered newest first.
	CreatedSince time.Time
	Page         int
	PerPage      int
}

// ObjectPage is one page of an object listing.
type ObjectPage struct {
	Items   []Object
	Page    int
	PerPage int
	Total   int64
}

// NewObject describes an object a bundle creates (validated against the
// class; unpublished unless Published).
type NewObject struct {
	ParentID  *int64
	Key       string
	ClassKey  string
	Data      map[string]any
	SortIndex int
	Published bool
}

// CreatedObject is the result of a bundle object creation.
type CreatedObject struct {
	ID   int64
	Key  string
	Path string
}

// ClassInfo identifies one object class for selection UIs.
type ClassInfo struct {
	ID   int64
	Key  string
	Name string
}

// Document is the public shape of one document.
type Document struct {
	SiteKey        string // populated by ListDocuments with IncludeSite or SiteKey
	ID             int64
	ParentID       *int64
	Key            string
	Path           string
	Type           string
	Template       string
	Language       string
	Published      bool
	SeoTitle       string
	SeoDescription string
	NavName        string
	// LinkTarget is the target of a link document (URL or path).
	LinkTarget string
	// TranslationGroupID links the language versions of one page.
	TranslationGroupID *int64
	UpdatedAt          time.Time
}

// DocumentFilter selects the documents of a listing. Every field is
// optional; the listing is ordered by path and rights-scoped (view).
type DocumentFilter struct {
	IncludeSite  bool   // resolve the most specific site root for each visible document
	SiteKey      string // optional exact match after access checks, before pagination
	Type         string // document | snippet | link | folder | email
	ExcludeTypes []string
	Language     string
	Published    *bool
	PathPrefix   string
	Query        string // key, path or navigation name
	UpdatedSince time.Time
	Page         int
	PerPage      int // default 50, max 500
}

// DocumentPage is one page of a document listing.
type DocumentPage struct {
	Items   []Document
	Page    int
	PerPage int
	Total   int64
}

// Language is one installed content language.
type Language struct {
	Code      string
	Name      string
	IsDefault bool
	Active    bool
	Fallbacks []string
}

// Asset is the public shape of one asset (file or folder).
type Asset struct {
	ID       int64
	Path     string
	Filename string
	Type     string // image | video | audio | document | folder | …
	MimeType string
	Width    int
	Height   int
}

// NewDocument describes a document a bundle creates.
type NewDocument struct {
	ParentID  *int64
	Key       string
	Type      string // document | snippet | link | folder | email
	Template  string
	Language  string
	SeoTitle  string
	NavName   string
	SortIndex int
}

// Editable is one named document editable (JSON data).
type Editable struct {
	Name string
	Type string
	Data map[string]any
}

// CreatedDocument is the result of a bundle document creation.
type CreatedDocument struct {
	ID   int64
	Key  string
	Path string
}

// Host is the service surface a bundle may use for core data: every
// read is rights-scoped with the supplied Access, every write is
// validated like a studio save (class definitions, editables
// sanitizing, versions, hooks, search index). Bundles never read or
// write core tables directly; their own data lives in their own tables
// through DB (docs/bundles.md).
type Host interface {
	// AccessFromRequest returns the access of the studio user of an
	// admin request (ErrNoAccess outside the admin plugin routes).
	AccessFromRequest(r *http.Request) (Access, error)
	// UserAccess resolves the current rights of a user, for background
	// work on behalf of that user (ErrNoAccess for unknown/disabled).
	UserAccess(ctx context.Context, userID int64) (Access, error)
	// SystemAccess is the explicit system identity (admin rights,
	// writes attributed to no user, each write logged with reason).
	// Never use it for work a user triggered.
	SystemAccess(reason string) Access

	// Can reports whether the access may exercise right on the element
	// kind and path.
	Can(ctx context.Context, access Access, kind, path, right string) (bool, error)

	// Object management (rights-scoped reads, validated writes).
	ListObjects(ctx context.Context, access Access, filter ObjectFilter) (ObjectPage, error)
	GetObject(ctx context.Context, access Access, id int64) (*Object, error)
	CreateObject(ctx context.Context, access Access, newObject NewObject) (CreatedObject, error)
	UpdateObject(ctx context.Context, access Access, id int64, data map[string]any) error
	PublishObject(ctx context.Context, access Access, id int64) error
	UnpublishObject(ctx context.Context, access Access, id int64) error
	DeleteObject(ctx context.Context, access Access, id int64) error
	EnsureFolder(ctx context.Context, access Access, path string) (int64, error)

	// Document management (n8n-style automations: create, edit and
	// publish pages from flows). Editables are validated and
	// sanitized like a studio save.
	GetDocument(ctx context.Context, access Access, id int64) (*Document, error)
	CreateDocument(ctx context.Context, access Access, newDocument NewDocument) (CreatedDocument, error)
	SaveDocumentEditables(ctx context.Context, access Access, id int64, editables []Editable) error
	PublishDocument(ctx context.Context, access Access, id int64, editables []Editable) error
	UnpublishDocument(ctx context.Context, access Access, id int64) error
	UpdateDocumentSettings(ctx context.Context, access Access, id int64, seoTitle, navName string) error
	DeleteDocument(ctx context.Context, access Access, id int64) error

	// Document reads beyond GetDocument: rights-scoped listing and the
	// stored editables (working state as the studio shows it: the saved
	// draft, or the published state when there is none).
	ListDocuments(ctx context.Context, access Access, filter DocumentFilter) (DocumentPage, error)
	DocumentEditables(ctx context.Context, access Access, id int64) ([]Editable, error)

	// GetAsset returns one asset (nil, nil when it does not exist).
	GetAsset(ctx context.Context, access Access, id int64) (*Asset, error)

	// Languages lists the installed content languages (default first).
	Languages(ctx context.Context) ([]Language, error)

	// Classes lists the object classes (id, key and name).
	Classes(ctx context.Context) ([]ClassInfo, error)

	// DB is the database handle for the bundle's OWN tables (created by
	// its migrations, prefixed with the bundle key, e.g. ai_flows). It
	// shares the core connection pool; core data goes through the
	// methods above, never through DB.
	DB() DB

	// SendMail sends a published email document with .Data and explicit
	// recipients through the configured SMTP transport (logged).
	SendMail(ctx context.Context, message site.EmailMessage) (site.EmailReceipt, error)

	// Scheduler returns the core cron scheduler for registering
	// recurring jobs and reading their status (nil when the host
	// runs without one, e.g. in tests).
	Scheduler() *jobs.Scheduler

	// Jobs returns the current background job list (monitoring).
	Jobs() []jobs.Job
}

// ProjectFile is one theme file of the project (path relative to the
// project, e.g. "templates/site/documents/angebot.html").
type ProjectFile struct {
	Path     string
	Size     int64
	Modified time.Time
}

// ProjectFileChange writes (Content) or removes (Delete) one theme file.
type ProjectFileChange struct {
	Path    string
	Content string
	Delete  bool
}

// DocumentThemeHost binds site-specific edits to a visible document.
type DocumentThemeHost interface {
	// ReadThemeSource includes inherited templates for proposal context.
	// Use ReadProjectFile for the actual override state and undo.
	ReadThemeSource(ctx context.Context, access Access, path string) (string, bool, error)
	// ThemeAccess validates a proposal target and selects its isolated theme.
	ThemeAccess(ctx context.Context, access Access, documentID int64) (Access, string, error)
}

// ProjectFilesHost is implemented by the core host (type-assert the
// Host): rights-checked access to the project's theme files. Only
// these paths exist for it:
//
//	templates/site/layout.html
//	templates/site/documents/<name>.html
//	templates/site/assets/<name>.css|js   (theme.css/theme.js load on every page)
//	bricks/<key>/brick.json|render.html|<name>.css|<name>.js
//
// Go code, configuration, core, studio and bundle files are out of
// reach. ApplyProjectFiles checks every change first (templates parse,
// bricks load), writes all or nothing and reloads templates and
// bricks. A failed write or reload restores the previous files. It needs the permission "theme.files" (admins have it).
type ProjectFilesHost interface {
	ProjectFiles(ctx context.Context, access Access) ([]ProjectFile, error)
	ReadProjectFile(ctx context.Context, access Access, path string) (content string, exists bool, err error)
	ApplyProjectFiles(ctx context.Context, access Access, changes []ProjectFileChange) error
}

// ImageAssetHost is implemented by the core host (type-assert the Host):
// external image edits (e.g. AI image editing) of image assets.
//
// ImageForEdit returns the upright pixels (EXIF orientation applied,
// metadata stripped) as PNG, scaled so the long side is at most maxSide
// (0 = 8192), with the resulting size. It needs the view right.
//
// SaveImageVersion stores an edited image as a new asset version: the
// bytes (PNG, JPEG, GIF, WebP, TIFF; at most 40 MB and 8192 px per side)
// are decoded and re-encoded in the asset's format, the original stays
// in the version history. It needs the save right of the user the
// access belongs to (system access is refused) and an unlocked asset.
type ImageAssetHost interface {
	ImageForEdit(ctx context.Context, access Access, id int64, maxSide int) (png []byte, width, height int, err error)
	SaveImageVersion(ctx context.Context, access Access, id int64, data []byte) (*Asset, error)
}

// DocumentDraftHost is implemented by the core host (type-assert the
// Host): the private editor draft of a user. The page editor and its
// preview show it as unsaved changes. Writing it creates no version and
// changes nothing for other users; only an explicit save or publish of
// the user does.
//
// DraftEditables returns that draft, or the working state when there is
// none. SaveDraftEditables replaces it (complete set, validated and
// sanitized like a save; needs the save right). System access is refused.
type DocumentDraftHost interface {
	DraftEditables(ctx context.Context, access Access, id int64) ([]Editable, error)
	SaveDraftEditables(ctx context.Context, access Access, id int64, editables []Editable) error
}

// ImageImport is an image a bundle brings in from outside.
type ImageImport struct {
	// Folder is the absolute asset folder; missing levels are created.
	Folder string
	// Filename without folder; the extension follows the stored format.
	Filename string
	Data     []byte
	// Alt and Title are the texts of Language ("" = every language).
	Language  string
	Alt       string
	Title     string
	Copyright string
	// SourceURL is where the image came from. Importing the same source
	// under the same name again returns the existing asset.
	SourceURL string
}

// ImageImportHost is implemented by the core host (type-assert the Host):
// it creates an image asset with its texts and copyright. The bytes
// (PNG, JPEG, GIF, WebP, TIFF; at most 40 MB and 8192 px per side) are
// decoded and re-encoded (long side at most 4096 px), so no embedded
// metadata or second payload survives. It runs with the rights of the
// user the access belongs to: "assets.upload" and the create right on
// the folder (system access is refused). Like every asset the image is
// public only once a published page uses it.
type ImageImportHost interface {
	ImportImage(ctx context.Context, access Access, image ImageImport) (*Asset, error)
}

// VideoImport is a video a bundle brings in from outside.
type VideoImport struct {
	// Folder is the absolute asset folder; missing levels are created.
	Folder string
	// Filename without folder; the extension follows the content.
	Filename string
	// Content is read once and streamed to the storage.
	Content io.Reader
	// Title is the text of Language ("" = every language).
	Language  string
	Title     string
	Copyright string
	// SourceURL is where the video came from. Importing the same source
	// under the same name again returns the existing asset.
	SourceURL string
}

// VideoImportHost is implemented by the core host (type-assert the Host):
// it creates a video asset (MP4 or WebM, at most 100 MB) with its title
// and copyright. The type is taken from the content; the file is not
// re-encoded. Rights are the same as for ImageImportHost.
type VideoImportHost interface {
	ImportVideo(ctx context.Context, access Access, video VideoImport) (*Asset, error)
}

// DB is the query surface for a bundle's own tables (pgx semantics).
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Worker is a long-running background task of a bundle. Start receives
// the server context (cancelled on shutdown); Stop is called on
// shutdown after Start returns.
type Worker interface {
	Start(ctx context.Context)
	Stop(ctx context.Context) error
}

// WorkerProvider is an optional Bundle extension point: bundles
// contributing background workers.
type WorkerProvider interface {
	Workers() []Worker
}

// CronJob is a recurring background task contributed by a bundle via
// CronJobProvider (or registered directly on the Host scheduler):
// an interval (Every) or a daily local time (DailyAt, "HH:MM").
// Overlapping runs are skipped; the run context ends at shutdown.
type CronJob struct {
	Name    string
	Every   time.Duration
	DailyAt string
	Run     func(ctx context.Context) error
}

// NavigationFilter is an optional Bundle extension point: it hides
// declared Studio entries for now, for example those of a feature that
// the operator has switched off. The host asks each time the Studio loads
// its menu. A hidden entry stays reachable by address, so the filter does
// not replace a permission.
type NavigationFilter interface {
	NavigationVisible(ctx context.Context, key string) bool
}

// CronJobProvider is an optional Bundle extension point: bundles
// contributing scheduled jobs. The core registers them on its
// scheduler at startup (names are prefixed with the bundle key).
type CronJobProvider interface {
	CronJobs() []CronJob
}

// Scheduler is the core cron scheduler (registration, status and
// manual triggers). Bundles usually only declare CronJobs; project
// code can create one via NewScheduler and pass it to the host.
type Scheduler = jobs.Scheduler

// NewScheduler creates a cron scheduler for project-level use:
// pass it to tonkago.WithScheduler and keep the reference to
// register jobs and read their status (e.g. in template helpers).
func NewScheduler() *Scheduler {
	return jobs.NewScheduler()
}

// PublicRoute is one route mounted outside the admin session area
// (e.g. newsletter confirm/unsubscribe endpoints). Paths are prefixed
// with "/b/" plus the bundle key.
type PublicRoute struct {
	Method  string
	Path    string
	Handler http.Handler
	// Aliases are further full paths of the same route below
	// "/_tonkago/<key>/", for links that were mailed before the route
	// moved into the bundle.
	Aliases []string
}

// PublicRouteProvider is an optional Bundle extension point: bundles
// contributing public (unauthenticated) routes.
type PublicRouteProvider interface {
	PublicRoutes() []PublicRoute
}

// MigrationProvider is an optional Bundle extension point: a
// goose-compatible migration FS applied at startup after the core
// migrations. Each bundle has its own version table
// (goose_bundle_<key>), so versions never collide with the core or
// with other bundles. Do not use numbers of the core (0001 and up) but
// an own range such as 930001: on the first start, versions that the
// shared core table already lists are adopted as applied and skipped.
type MigrationProvider interface {
	Migrations() fs.FS
}

// TranslationRow is one key/text pair of a bundle translation catalog.
// Keys are clean English identifiers (dot-case); texts are the UI
// strings of one language.
type TranslationRow struct {
	Key      string
	Language string
	Text     string
}

// TranslationCatalog carries the rows of one translation domain (the
// bundle's own UI domain or "studio").
type TranslationCatalog struct {
	Domain string
	Rows   []TranslationRow
}

// TranslationProvider is an optional Bundle extension point: bundles
// supplying catalogs for translations install. Missing keys are
// added only; overwriting happens through the explicit translations
// API. Invalid rows abort the server start.
type TranslationProvider interface {
	Translations() []TranslationCatalog
}

// HostAware is an optional Bundle extension point: the host calls
// BindHost once at startup before any bundle handler runs.
type HostAware interface {
	BindHost(Host)
}

// BrickSource carries one bundle's area bricks: an FS laid out as
// <Root>/<key>/brick.json + render.html (the same folder shape as the
// project bricks directory). Root may be "." when the FS root already
// is the bricks folder.
type BrickSource struct {
	FS   fs.FS
	Root string
}

// BrickControllerProvider is an optional Bundle extension point: Go
// logic for the bundle's bricks (template values before render and
// the POST of a form inside the brick), keyed by brick key. A project
// registration (tonkago.WithBrickController) for the same key wins.
type BrickControllerProvider interface {
	BrickControllers() map[string]site.BrickController
}

// BrickProvider is an optional Bundle extension point: bundles
// shipping area bricks inside the compiled binary. Bundle bricks are
// the fallback set — a project bricks folder with the same key in the
// bricks directory (TONKAGO_BRICKS_DIR) overrides the bundle's brick,
// so projects can restyle or replace bundle bricks without forking
// the bundle (docs/bundles.md).
type BrickProvider interface {
	Bricks() BrickSource
}

// DirectoryUser is the public shape of a studio user in the directory
// (no e-mail address, no credentials).
type DirectoryUser struct {
	ID          int64
	Username    string
	DisplayName string
	IsAdmin     bool
	Active      bool
}

// DirectoryRole is the public shape of a role.
type DirectoryRole struct {
	ID   int64
	Name string
}

// EventHost publishes events on the host's event bus (docs/events.md).
// The name must be lower case with dots and outside the host namespaces
// (document., object., asset., security., form., mail., page., search.,
// job., system., custom.), e.g. "shop.order.paid"; data must
// be JSON (≤16 KB). Subscribers and automations receive the event.
type EventHost interface {
	EmitEvent(ctx context.Context, name string, data map[string]any) error
}

// DirectoryHost is an optional host extension (type assertion on the
// host) for bundles that assign settings to people or roles, e.g. AI
// usage limits. Directory needs admin access; UserRoleIDs answers only
// for the calling user (or any user with admin access).
type DirectoryHost interface {
	Directory(ctx context.Context, access Access) ([]DirectoryUser, []DirectoryRole, error)
	UserRoleIDs(ctx context.Context, access Access, userID int64) ([]int64, error)
}

// DocumentSettingsPatch changes single settings of a document; nil
// fields stay as stored.
type DocumentSettingsPatch struct {
	SeoTitle       *string
	SeoDescription *string
	NavName        *string
	NavTitle       *string
	// NavHidden keeps the page out of the navigation.
	NavHidden *bool
	// EmailSubject is the subject of an email document, one line. It may
	// contain placeholders such as {{ Number }}.
	EmailSubject *string
}

// DocumentSettingsHost is an optional host extension (type assertion on
// the host): PatchDocumentSettings changes only the given settings, with
// the save right of the user (and the publish right on a published
// document, settings have no draft). Texts are trimmed, at most 1000
// characters.
type DocumentSettingsHost interface {
	PatchDocumentSettings(ctx context.Context, access Access, id int64, patch DocumentSettingsPatch) error
}

// DocumentTranslationHost is optional. The transform receives working content
// and must return draft content. The host owns paths, permissions and links.
type DocumentTranslationHost interface {
	TranslateDocumentBranch(context.Context, Access, int64, string, bool, int64, func(int, int, string), func(string, []Editable) ([]Editable, error)) (created, kept int, err error)
}

// ActionHost lets a bundle veto a custom operation before it runs and
// attribute events to the caller. Names include the bundle key.
type ActionHost interface {
	BeforeAction(context.Context, Access, string, map[string]any) error
	EmitAction(context.Context, Access, string, map[string]any) error
}
