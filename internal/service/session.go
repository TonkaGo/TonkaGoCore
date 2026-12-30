package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/alexedwards/scs/pgxstore"
	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewSessionManager builds the server-side session manager (scs + pgxstore).
// The cookie carries only the session ID (HttpOnly, Secure per config,
// SameSite Lax); the 8-hour inactivity timeout and the 24-hour absolute
// ceiling follow ARCHITECTURE.md §13.
func NewSessionManager(pool *pgxpool.Pool, cookieSecure bool) *scs.SessionManager {
	return NewSessionManagerWithStore(pgxstore.New(pool), cookieSecure)
}

// NewSessionManagerWithStore builds the session manager for an existing
// store, so tests can disable the background cleanup.
func NewSessionManagerWithStore(store scs.CtxStore, cookieSecure bool) *scs.SessionManager {
	manager := scs.New()
	manager.ErrorFunc = sessionError
	manager.Store = store
	manager.IdleTimeout = 8 * time.Hour
	manager.Lifetime = 24 * time.Hour
	manager.Cookie.HttpOnly = true
	manager.Cookie.Secure = cookieSecure
	manager.Cookie.SameSite = http.SameSiteLaxMode
	// Tokens are stored hashed in the sessions table, so a database
	// dump does not yield live sessions.
	manager.HashTokenInStore = true
	return manager
}

// ClientGone tells whether a request failed only because the visitor left the
// page or closed the connection. Nobody reads the answer, so it is no error.
func ClientGone(r *http.Request, err error) bool {
	return errors.Is(err, context.Canceled) && errors.Is(r.Context().Err(), context.Canceled)
}

func sessionError(w http.ResponseWriter, r *http.Request, err error) {
	if ClientGone(r, err) {
		return
	}
	slog.ErrorContext(r.Context(), "session failed", "error", err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}
