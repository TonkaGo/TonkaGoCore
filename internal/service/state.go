package service

import (
	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AppState bundles everything handlers need. Dependencies are wired in
// cmd/patina; there is no mutable global state.
type AppState struct {
	Config   Config
	Pool     *pgxpool.Pool
	Auth     *AuthService
	Sessions *scs.SessionManager
}

func NewAppState(config Config, pool *pgxpool.Pool, auth *AuthService, sessions *scs.SessionManager) *AppState {
	return &AppState{Config: config, Pool: pool, Auth: auth, Sessions: sessions}
}
