package bundlehost

import (
	"context"

	"fmt"
	"log/slog"
	"net/http"
	"net/netip"

	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/eventbus"
	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
	"github.com/TonkaGo/TonkaGoCore/internal/jobs"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// Host adapts the internal services to the public bundle.Host:
// rights-scoped reads, validated writes, class lookup and mail sending
// (ARCHITECTURE.md §Erweiterbarkeit). Each bundle gets its own copy
// (ForBundle) so system writes are logged with the bundle key.
type Host struct {
	// bus is the event bus (bundle.EventHost); nil disables EmitEvent.
	bus       *eventbus.Bus
	registry  *hooks.Registry
	key       string
	objects   *service.ObjectService
	classes   *service.ClassService
	mails     *service.MailService
	documents *service.DocumentService
	assets    *service.AssetService
	languages *service.LanguageService
	settings  *service.SettingsService
	// collections and options back bundle.SchemaHost.
	collections *service.FieldCollectionService
	options     *service.SelectOptionService
	auth        *service.AuthService
	pool        *pgxpool.Pool
	scheduler   *jobs.Scheduler
	jobs        *jobs.Manager
	// projectFiles backs bundle.ProjectFilesHost (theme files).
	projectFiles *projectFiles
	// urls, objectQuery, allowClient and clientAddress back the optional host
	// extensions in mail.go.
	urls          *service.URLService
	captcha       *service.CaptchaService
	objectQuery   *store.ObjectQuery
	allowClient   func(*http.Request) (time.Duration, error)
	clientAddress func(*http.Request) (netip.Addr, error)
	// users and roles back bundle.DirectoryHost.
	users *store.Users
	roles *store.Roles
}

// New adapts the initialized application services. Each bundle receives a
// keyed copy, sharing a single project file lock and reload callback.
func New(state *service.AppState, users *store.Users, query *store.ObjectQuery, funcs render.Option, reload func() error) *Host {
	return &Host{
		bus: state.EventBus, objects: state.Objects, classes: state.Classes, mails: state.Mails, documents: state.Documents,
		collections: state.FieldCollections, options: state.SelectOptions,
		assets: state.Assets, languages: state.Languages, settings: state.Settings, auth: state.Auth, pool: state.Pool,
		scheduler: state.Scheduler, jobs: state.Jobs, users: users, roles: state.Roles,
		urls: state.URLs, captcha: state.Captcha, objectQuery: query, allowClient: state.AllowClient, clientAddress: state.ClientAddress,
		projectFiles: &projectFiles{themesDir: state.Config.ThemesDir, bricksDir: state.Config.BricksDir, brickTypes: state.Bricks, renderOptions: []render.Option{funcs}, reload: reload},
	}
}

// ForBundle returns the host copy bound to one bundle key.
func (h *Host) ForBundle(key string) *Host {
	copied := *h
	copied.key = key
	return &copied
}

// toCoreAccess maps the opaque bundle access to the core rights (the
// zero value maps to "no rights"; workspaces and class whitelist ride
// along, so non-admin users see exactly what the studio shows them).
func (h *Host) toCoreAccess(access bundle.Access) core.UserAccess {
	return bundleaccess.Core(access)
}

// system reports a system write and logs it with bundle and reason.
func (h *Host) system(access bundle.Access, operation string, id int64) bool {
	if !access.IsSystem() {
		return false
	}
	slog.Info("bundle system write", "bundle", h.key, "reason", access.Reason(), "operation", operation, "id", id)
	return true
}

func (h *Host) AccessFromRequest(r *http.Request) (bundle.Access, error) {
	if access, ok := bundleaccess.FromRequest(r.Context()); ok {
		return access, nil
	}
	return bundle.Access{}, bundle.ErrNoAccess
}

func (h *Host) UserAccess(ctx context.Context, userID int64) (bundle.Access, error) {
	if h.auth == nil || userID <= 0 {
		return bundle.Access{}, bundle.ErrNoAccess
	}
	user, err := h.auth.FindUser(ctx, userID)
	if err != nil {
		return bundle.Access{}, err
	}
	if user == nil || !user.Active {
		return bundle.Access{}, bundle.ErrNoAccess
	}
	access, err := h.auth.Access(ctx, userID)
	if err != nil {
		return bundle.Access{}, err
	}
	return bundleaccess.FromUser(access), nil
}

func (h *Host) SystemAccess(reason string) bundle.Access {
	if h.key != "" {
		reason = h.key + ": " + reason
	}
	return bundleaccess.System(reason)
}

func (h *Host) DB() bundle.DB {
	if h.pool == nil {
		return nil
	}
	return h.pool
}

func (h *Host) Can(ctx context.Context, access bundle.Access, kind, path, right string) (bool, error) {
	elementType, err := core.ParseElementType(kind)
	if err != nil {
		return false, err
	}
	pathRight, err := parsePathRight(right)
	if err != nil {
		return false, err
	}
	return h.toCoreAccess(access).Allows(elementType, path, pathRight), nil
}

func parsePathRight(right string) (core.PathRight, error) {
	switch right {
	case bundle.RightList:
		return core.RightList, nil
	case bundle.RightView:
		return core.RightView, nil
	case bundle.RightCreate:
		return core.RightCreate, nil
	case bundle.RightSave:
		return core.RightSave, nil
	case bundle.RightPublish:
		return core.RightPublish, nil
	case bundle.RightRename:
		return core.RightRename, nil
	case bundle.RightDelete:
		return core.RightDelete, nil
	default:
		return 0, fmt.Errorf("unknown path right: %s", right)
	}
}

func (h *Host) Scheduler() *jobs.Scheduler {
	return h.scheduler
}

func (h *Host) Jobs() []jobs.Job {
	if h.jobs == nil {
		return nil
	}
	return h.jobs.List()
}

func (h *Host) SendMail(ctx context.Context, message site.EmailMessage) (site.EmailReceipt, error) {
	sender := service.NewPageEmailSender(h.mails)
	if sender == nil {
		return site.EmailReceipt{}, fmt.Errorf("%w: mail is unavailable", core.ErrInvalid)
	}
	return sender.Send(ctx, message)
}

func (h *Host) Languages(ctx context.Context) ([]bundle.Language, error) {
	if h.languages == nil {
		return nil, core.ErrNotFound
	}
	list, err := h.languages.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]bundle.Language, 0, len(list))
	for _, language := range list {
		entry := bundle.Language{Code: language.Code, Name: language.Name, IsDefault: language.IsDefault, Active: language.Active, Fallbacks: language.Fallbacks}
		if language.IsDefault {
			out = append([]bundle.Language{entry}, out...)
			continue
		}
		out = append(out, entry)
	}
	return out, nil
}

// SetDatabase scopes direct SQL on a bound host. CMS services keep the Core pool.
func (h *Host) SetDatabase(db *pgxpool.Pool) { h.pool = db }
