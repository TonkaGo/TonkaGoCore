package service

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config is the runtime configuration, read from TONKAGO_* environment
// variables (ARCHITECTURE.md §15).
//
// Code and mutable data are kept apart: the application ships read-only
// code and built-in templates, while everything a deployment may change
// lives under DataDir (default ./data): storage/, templates/, static/ and
// extensions/.
type Config struct {
	DatabaseURL         string
	BindAddr            string
	MaxConnections      uint32
	SessionSecret       string
	CookieSecure        bool
	DataDir             string
	BuiltinTemplatesDir string
	LogFilter           string

	// Version retention per element type (ARCHITECTURE.md §5.7, rule 9):
	// how many of the newest versions to keep and how old a version may be
	// before the cleanup job deletes it.
	VersionsKeepStepsDocuments int
	VersionsKeepDaysDocuments  int
	VersionsKeepStepsAssets    int
	VersionsKeepDaysAssets     int
	VersionsKeepStepsObjects   int
	VersionsKeepDaysObjects    int

	// AllowedOrigins holds the CORS origins allowed to call the studio
	// API (TONKAGO_CORS_ALLOWED_ORIGINS, comma separated; empty = CORS off).
	AllowedOrigins []string
	// AdminDistDir serves the built TonkaGo-Studio (frontend/dist) under
	// /admin when set (TONKAGO_ADMIN_DIST_DIR).
	AdminDistDir string
}

// DatabaseConfig holds database connection settings.
//
// Migrations and CLI commands only need these; the full Config (including
// the session secret) is only required to serve HTTP.
type DatabaseConfig struct {
	URL            string
	MaxConnections uint32
}

// LoadDatabaseConfig reads TONKAGO_DATABASE_URL and
// TONKAGO_DB_MAX_CONNECTIONS.
func LoadDatabaseConfig() (DatabaseConfig, error) {
	url, err := requiredEnv("TONKAGO_DATABASE_URL")
	if err != nil {
		return DatabaseConfig{}, err
	}
	maxConnections, err := parseUint32Env("TONKAGO_DB_MAX_CONNECTIONS", 10)
	if err != nil {
		return DatabaseConfig{}, err
	}
	return DatabaseConfig{URL: url, MaxConnections: maxConnections}, nil
}

// LoadConfig reads configuration from TONKAGO_* environment variables.
func LoadConfig() (Config, error) {
	database, err := LoadDatabaseConfig()
	if err != nil {
		return Config{}, err
	}
	sessionSecret, err := requiredEnv("TONKAGO_SESSION_SECRET")
	if err != nil {
		return Config{}, err
	}
	if len(sessionSecret) < 64 {
		return Config{}, ConfigError{Message: "TONKAGO_SESSION_SECRET must be at least 64 characters"}
	}

	bindAddr, err := optionalEnv("TONKAGO_BIND_ADDR", "0.0.0.0:8080")
	if err != nil {
		return Config{}, err
	}
	cookieSecure, err := parseBoolEnv("TONKAGO_COOKIE_SECURE", true)
	if err != nil {
		return Config{}, err
	}
	dataDir, err := optionalEnv("TONKAGO_DATA_DIR", "./data")
	if err != nil {
		return Config{}, err
	}
	builtinTemplatesDir, err := optionalEnv("TONKAGO_BUILTIN_TEMPLATES_DIR", "templates")
	if err != nil {
		return Config{}, err
	}
	logFilter, err := optionalEnv("TONKAGO_LOG", "info,tonkago=debug")
	if err != nil {
		return Config{}, err
	}

	config := Config{
		DatabaseURL:         database.URL,
		BindAddr:            bindAddr,
		MaxConnections:      database.MaxConnections,
		SessionSecret:       sessionSecret,
		CookieSecure:        cookieSecure,
		DataDir:             dataDir,
		BuiltinTemplatesDir: builtinTemplatesDir,
		LogFilter:           logFilter,
	}
	if config.VersionsKeepStepsDocuments, err = parsePositiveIntEnv("TONKAGO_VERSIONS_KEEP_STEPS_DOCUMENTS", 10); err != nil {
		return Config{}, err
	}
	if config.VersionsKeepDaysDocuments, err = parsePositiveIntEnv("TONKAGO_VERSIONS_KEEP_DAYS_DOCUMENTS", 30); err != nil {
		return Config{}, err
	}
	if config.VersionsKeepStepsAssets, err = parsePositiveIntEnv("TONKAGO_VERSIONS_KEEP_STEPS_ASSETS", 10); err != nil {
		return Config{}, err
	}
	if config.VersionsKeepDaysAssets, err = parsePositiveIntEnv("TONKAGO_VERSIONS_KEEP_DAYS_ASSETS", 30); err != nil {
		return Config{}, err
	}
	if config.VersionsKeepStepsObjects, err = parsePositiveIntEnv("TONKAGO_VERSIONS_KEEP_STEPS_OBJECTS", 10); err != nil {
		return Config{}, err
	}
	if config.VersionsKeepDaysObjects, err = parsePositiveIntEnv("TONKAGO_VERSIONS_KEEP_DAYS_OBJECTS", 30); err != nil {
		return Config{}, err
	}
	allowedOrigins, err := optionalEnv("TONKAGO_CORS_ALLOWED_ORIGINS", "")
	if err != nil {
		return Config{}, err
	}
	config.AllowedOrigins = splitOrigins(allowedOrigins)
	if config.AdminDistDir, err = optionalEnv("TONKAGO_ADMIN_DIST_DIR", ""); err != nil {
		return Config{}, err
	}
	return config, nil
}

// splitOrigins trims a comma separated origin list.
func splitOrigins(raw string) []string {
	if raw == "" {
		return nil
	}
	origins := make([]string, 0)
	for _, origin := range strings.Split(raw, ",") {
		origin = strings.TrimSpace(origin)
		if origin != "" {
			origins = append(origins, origin)
		}
	}
	return origins
}

// TemplatesDir is the directory for user-overridable templates (persistent
// volume).
func (c Config) TemplatesDir() string {
	return filepath.Join(c.DataDir, "templates")
}

// BricksDir is the directory for brick extensions (persistent volume).
// Each brick is a folder: brick.json manifest + render.html view.
func (c Config) BricksDir() string {
	return filepath.Join(c.DataDir, "bricks")
}

// EditablesDir is the directory for additional editable types
// (persistent volume); the core types cannot be overridden.
func (c Config) EditablesDir() string {
	return filepath.Join(c.DataDir, "editables")
}

// StaticDir is the directory for user static assets (persistent volume).
func (c Config) StaticDir() string {
	return filepath.Join(c.DataDir, "static")
}

// StorageDir is the directory for uploaded files (persistent volume).
func (c Config) StorageDir() string {
	return filepath.Join(c.DataDir, "storage")
}

// ExtensionsDir is the directory for extensions/plugins (persistent
// volume, post-v1).
func (c Config) ExtensionsDir() string {
	return filepath.Join(c.DataDir, "extensions")
}

// EnsureDataDirs creates the mutable data directories if they do not exist
// yet.
func (c Config) EnsureDataDirs() error {
	for _, dir := range []string{
		c.TemplatesDir(),
		c.StaticDir(),
		c.StorageDir(),
		c.ExtensionsDir(),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return nil
}

func requiredEnv(key string) (string, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return "", ConfigError{Message: key + " is required"}
	}
	return value, nil
}

func optionalEnv(key, fallback string) (string, error) {
	if value, ok := os.LookupEnv(key); ok {
		return value, nil
	}
	return fallback, nil
}

func parseUint32Env(key string, fallback uint32) (uint32, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	parsed, err := strconv.ParseUint(value, 10, 32)
	if err != nil {
		return 0, ConfigError{Message: key + " must be a positive integer"}
	}
	return uint32(parsed), nil
}

func parsePositiveIntEnv(key string, fallback int) (int, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		return 0, ConfigError{Message: key + " must be a positive integer"}
	}
	return parsed, nil
}

func parseBoolEnv(key string, fallback bool) (bool, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	switch strings.ToLower(value) {
	case "1", "true", "yes", "on":
		return true, nil
	case "0", "false", "no", "off":
		return false, nil
	default:
		return false, ConfigError{Message: key + " must be a boolean"}
	}
}
