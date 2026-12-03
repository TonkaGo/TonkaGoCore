package service

import (
	"net/http"
	"time"

	"github.com/alexedwards/scs/pgxstore"
	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewSessionManager builds the server-side session manager (scs + pgxstore).
// The cookie carries only the session ID (HttpOnly, Secure per config,
// SameSite Lax); the 8-hour inactivity timeout mirrors the Rust layer, and
// the 24-hour absolute lifetime matches the scs default (ARCHITECTURE_GO.md
// §13 lists idle and absolute timeouts).
func NewSessionManager(pool *pgxpool.Pool, cookieSecure bool) *scs.SessionManager {
	return NewSessionManagerWithStore(pgxstore.New(pool), cookieSecure)
}

// NewSessionManagerWithStore builds the session manager for an existing
// store, so tests can disable the background cleanup.
func NewSessionManagerWithStore(store scs.CtxStore, cookieSecure bool) *scs.SessionManager {
	manager := scs.New()
	manager.Store = store
	manager.IdleTimeout = 8 * time.Hour
	manager.Cookie.HttpOnly = true
	manager.Cookie.Secure = cookieSecure
	manager.Cookie.SameSite = http.SameSiteLaxMode
	return manager
}
