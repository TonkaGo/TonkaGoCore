package service

import (
	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tonkago/tonkago/internal/bricks"
	"github.com/tonkago/tonkago/internal/cache"
	"github.com/tonkago/tonkago/internal/events"
	"github.com/tonkago/tonkago/internal/jobs"
)

// AppState bundles everything handlers need. Dependencies are wired in
// cmd/tonkago; there is no mutable global state.
type AppState struct {
	Config     Config
	Pool       *pgxpool.Pool
	Auth       *AuthService
	Sessions   *scs.SessionManager
	Classes    *ClassService
	Objects    *ObjectService
	Languages  *LanguageService
	Users      *UserService
	Settings   *SettingsService
	Assets     *AssetService
	Documents  *DocumentService
	Thumbnails *ThumbnailConfigService
	Bricks     *bricks.Registry
	Editables  *bricks.Registry
	// Events fans element and job events out to the studio (SSE); nil
	// in tests without a hub.
	Events *events.Hub
	// Cache holds the shared cache (memory or Redis); nil disables the
	// SSR output cache.
	Cache cache.Cache
	// Jobs runs asynchronous background jobs; nil in tests without a
	// manager.
	Jobs *jobs.Manager
}

// NewAppState wires the state; bricks and editables default to empty
// registries when nil is passed (tests without extension folders).
func NewAppState(config Config, pool *pgxpool.Pool, auth *AuthService, sessions *scs.SessionManager, classes *ClassService, objects *ObjectService, languages *LanguageService, users *UserService, settings *SettingsService, assets *AssetService, documents *DocumentService, thumbnails *ThumbnailConfigService) *AppState {
	state := &AppState{
		Config: config, Pool: pool, Auth: auth, Sessions: sessions,
		Classes: classes, Objects: objects, Languages: languages, Users: users,
		Settings: settings, Assets: assets, Documents: documents, Thumbnails: thumbnails,
	}
	state.Bricks, _ = bricks.LoadBricks("")
	state.Editables, _ = bricks.LoadEditables("")
	return state
}

// Emit publishes an event when the state carries a hub (nil-safe); the
// timestamp is stamped by the hub.
func (s *AppState) Emit(event events.Event) {
	if s.Events != nil {
		s.Events.Publish(event)
	}
}
