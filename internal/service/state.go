package service

import (
	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AppState bundles everything handlers need. Dependencies are wired in
// cmd/patina; there is no mutable global state.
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
}

func NewAppState(config Config, pool *pgxpool.Pool, auth *AuthService, sessions *scs.SessionManager, classes *ClassService, objects *ObjectService, languages *LanguageService, users *UserService, settings *SettingsService, assets *AssetService, documents *DocumentService, thumbnails *ThumbnailConfigService) *AppState {
	return &AppState{Config: config, Pool: pool, Auth: auth, Sessions: sessions, Classes: classes, Objects: objects, Languages: languages, Users: users, Settings: settings, Assets: assets, Documents: documents, Thumbnails: thumbnails}
}
