// Package bundle is the public SDK for compiled TonkaGo bundles
// (ARCHITECTURE.md §Erweiterbarkeit): the host interface injected at
// startup, the access and object types of the object API, and the
// optional lifecycle extension points (workers, public routes,
// migrations, bricks). Bundles register through tonkago.WithBundle.
package bundle

import (
	"context"
	"io/fs"
	"net/http"
	"time"

	"github.com/tonkago/tonkago/internal/jobs"
	"github.com/tonkago/tonkago/site"
)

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

// Access carries the caller identity of a host call. Non-admin access
// without workspace grants sees nothing; the host resolves the rights
// from the roles of the current user.
type Access struct {
	UserID            int64
	IsAdmin           bool
	GlobalPermissions map[string]bool
}

// Has reports whether a global permission (e.g. "assets.upload") is
// granted.
func (a Access) Has(permission string) bool {
	return a.IsAdmin || a.GlobalPermissions[permission]
}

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
	Page      int
	PerPage   int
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
	Key  string
	Name string
}

// Document is the public shape of one document.
type Document struct {
	ID        int64
	Key       string
	Path      string
	Type      string
	Template  string
	Language  string
	Published bool
	SeoTitle  string
	NavName   string
}

// NewDocument describes a document a bundle creates.
type NewDocument struct {
	ParentID  *int64
	Key       string
	Type      string // page | snippet | link | folder | email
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

// Host is the service surface a bundle may use. Reads are
// rights-scoped with the supplied Access, writes are validated against
// the class definitions; system-attributed mutations happen when
// access.UserID is 0.
type Host interface {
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

	// Classes lists the object classes (key and name).
	Classes(ctx context.Context) ([]ClassInfo, error)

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
}

// PublicRouteProvider is an optional Bundle extension point: bundles
// contributing public (unauthenticated) routes.
type PublicRouteProvider interface {
	PublicRoutes() []PublicRoute
}

// MigrationProvider is an optional Bundle extension point: a
// goose-compatible migration FS applied at startup after the core
// migrations. Versions share the core version space; use high, distinct
// numbers.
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
// installing UI translation catalogs at startup. Missing keys are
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

// BrickProvider is an optional Bundle extension point: bundles
// shipping area bricks inside the compiled binary. Bundle bricks are
// the fallback set — a project bricks folder with the same key in the
// bricks directory (TONKAGO_BRICKS_DIR) overrides the bundle's brick,
// so projects can restyle or replace bundle bricks without forking
// the bundle (docs/bundles.md).
type BrickProvider interface {
	Bricks() BrickSource
}
