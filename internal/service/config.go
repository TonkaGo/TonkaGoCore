package service

import (
	"math"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config is the runtime configuration, read from TONKAGO_* environment
// variables (ARCHITECTURE.md Ã‚Â§15).
//
// Code and mutable data are kept apart: the application ships read-only
// code (including the protected base editables), while everything a
// deployment may change lives under DataDir (default ./var, Referenz-CMS
// style): storage/, cache/, static/ and extensions/. Site templates
// (themes) and bricks are project assets Ã¢â‚¬â€ they live outside the data
// directory, by default under ./templates.
type Config struct {
	DatabaseURL    string
	BindAddr       string
	MaxConnections uint32
	SessionSecret  string
	CookieSecure   bool
	FormRateLimit  int32
	FormRateWindow int32
	TrustedProxies []netip.Prefix
	DataDir        string
	LogFilter      string
	// PublicScheme is the scheme for absolute URLs built without a
	// request context (TONKAGO_PUBLIC_SCHEME, http|https, default https).
	PublicScheme string

	// Version retention per element type (ARCHITECTURE.md Ã‚Â§5.7, rule 9):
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
	// AdminDistDir serves the built TonkaGo-Studio (studio/dist) under
	// /admin when set (TONKAGO_ADMIN_DIST_DIR).
	AdminDistDir string

	// ThemesDir holds the active site templates (the customer theme;
	// TONKAGO_THEMES_DIR, default <data>/templates). The core only ships
	// a minimal built-in fallback and never writes here.
	ThemesDir string
	// BricksDir holds the brick extensions (TONKAGO_BRICKS_DIR, default
	// <data>/bricks). Missing brick folders are seeded from the shipped
	// set on first start; existing files are never overwritten.
	BricksDir string
	// EditablesDir holds additional editable types (TONKAGO_EDITABLES_DIR,
	// default <data>/editables); the base types are fixed in the core.
	EditablesDir string
	// WorkflowsFile is the project workflow definition file
	// (TONKAGO_WORKFLOWS_FILE, default <data>/config/workflows.json).
	WorkflowsFile string

	// SMTP settings for the mail sending (editor-style email settings;
	// empty host disables the sending).
	// Captcha of site forms (form.Definition.Captcha; empty provider
	// = no captcha available).
	Captcha CaptchaConfig
	// FormUploadMax caps a multipart form request in bytes
	// (TONKAGO_FORM_UPLOAD_MAX_MB, default 20).
	FormUploadMax int64

	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string
	// SMTPRequireTLS refuses to send (login codes, password mails)
	// when the server offers no STARTTLS. Only a local mail catcher
	// (Mailpit) should turn it off: TONKAGO_SMTP_REQUIRE_TLS=false.
	SMTPRequireTLS bool
	// MailDebugTo redirects every outgoing mail to these addresses
	// (editor debug email addresses; comma separated). Empty sends to
	// the envelope recipients.
	MailDebugTo string
	// NewsletterHourlyLimit is the global newsletter send rate in mails
	// per hour (TONKAGO_NEWSLETTER_HOURLY_LIMIT, default 60; 0 disables
	// the queue dispatcher entirely).
	NewsletterHourlyLimit int32
	// CacheURL points at a Redis instance for the shared cache
	// (TONKAGO_CACHE_URL, e.g. redis://host:6379; empty = in-process
	// memory cache).
	CacheURL string
	// SSRCacheTTL is the TTL of the public page output cache in seconds
	// (TONKAGO_SSR_CACHE_TTL, default 300; 0 disables the cache).
	SSRCacheTTL int
	// SearchURL points at the OpenSearch backend
	// (TONKAGO_SEARCH_URL, e.g. http://opensearch:9200; empty = search
	// disabled, the admin search falls back to SQL).
	SearchURL string
	// OIDC configures the optional OpenID Connect login
	// (TONKAGO_OIDC_ISSUER, _CLIENT_ID, _CLIENT_SECRET; empty issuer
	// disables the button). Authorization Code flow with PKCE.
	OIDCIssuer       string
	OIDCClientID     string
	OIDCClientSecret string
	// OIDCProviderKey namespaces identities (auth_identities.provider);
	// defaults to the issuer host when empty.
	OIDCProviderKey string
	// OIDCAllowEmailJIT allows first-login provisioning by verified
	// email match (TONKAGO_OIDC_ALLOW_EMAIL_JIT, default true).
	OIDCAllowEmailJIT bool
	// PasswordLoginDisabled turns the password step off globally
	// (TONKAGO_PASSWORD_LOGIN_DISABLED, default false). OIDC and
	// passkey login stay available; keep an admin account break-glass
	// in mind (CLI reset).
	PasswordLoginDisabled bool
	// WebAuthnRPID / WebAuthnRPOrigin configure passkeys
	// (TONKAGO_WEBAUTHN_RP_ID, _RP_ORIGIN; defaults: RP ID = host part
	// of the origin, origin = http://127.0.0.1:8080 in dev). Empty RP
	// ID disables passkeys.
	WebAuthnRPID     string
	WebAuthnRPOrigin string
	// WebAuthnRPName is the relying-party display name shown by
	// authenticators (default "TonkaGo Studio").
	WebAuthnRPName string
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
	// The published example secret (change-me-...) satisfies the
	// length check but is known to anyone reading the repository:
	// accepting it would let them forge form tokens and OIDC state
	// cookies. Reject it (and obvious variants) outright.
	if strings.Contains(strings.ToLower(sessionSecret), "change-me") {
		return Config{}, ConfigError{Message: "TONKAGO_SESSION_SECRET must not contain the published example placeholder (change-me); generate one with: openssl rand -hex 48"}
	}

	bindAddr, err := optionalEnv("TONKAGO_BIND_ADDR", "0.0.0.0:8080")
	if err != nil {
		return Config{}, err
	}
	cookieSecure, err := parseBoolEnv("TONKAGO_COOKIE_SECURE", true)
	if err != nil {
		return Config{}, err
	}
	dataDir, err := optionalEnv("TONKAGO_DATA_DIR", "./var")
	if err != nil {
		return Config{}, err
	}
	logFilter, err := optionalEnv("TONKAGO_LOG", "info,tonkago=debug")
	if err != nil {
		return Config{}, err
	}

	config := Config{
		DatabaseURL:    database.URL,
		BindAddr:       bindAddr,
		MaxConnections: database.MaxConnections,
		SessionSecret:  sessionSecret,
		CookieSecure:   cookieSecure,
		DataDir:        dataDir,
		LogFilter:      logFilter,
	}
	formLimit, err := parsePositiveIntEnv("TONKAGO_FORM_RATE_LIMIT", 10)
	if err != nil {
		return Config{}, err
	}
	formWindow, err := parsePositiveIntEnv("TONKAGO_FORM_RATE_WINDOW_SECONDS", 60)
	if err != nil {
		return Config{}, err
	}
	if formLimit >= math.MaxInt32 || formWindow > math.MaxInt32 {
		return Config{}, ConfigError{Message: "form rate limit settings are too large"}
	}
	config.FormRateLimit = int32(formLimit)
	config.FormRateWindow = int32(formWindow)
	uploadMax, err := parsePositiveIntEnv("TONKAGO_FORM_UPLOAD_MAX_MB", 20)
	if err != nil {
		return Config{}, err
	}
	if uploadMax > 200 {
		return Config{}, ConfigError{Message: "TONKAGO_FORM_UPLOAD_MAX_MB must be at most 200"}
	}
	config.FormUploadMax = int64(uploadMax) << 20
	captchaProvider, err := optionalEnv("TONKAGO_CAPTCHA_PROVIDER", "")
	if err != nil {
		return Config{}, err
	}
	if captchaProvider = strings.ToLower(strings.TrimSpace(captchaProvider)); captchaProvider != "" {
		if !ValidCaptchaProvider(captchaProvider) {
			return Config{}, ConfigError{Message: "TONKAGO_CAPTCHA_PROVIDER must be recaptcha-v3, recaptcha-v2, turnstile or hcaptcha"}
		}
		siteKey, err := optionalEnv("TONKAGO_CAPTCHA_SITE_KEY", "")
		if err != nil {
			return Config{}, err
		}
		secret, err := optionalEnv("TONKAGO_CAPTCHA_SECRET", "")
		if err != nil {
			return Config{}, err
		}
		if strings.TrimSpace(siteKey) == "" || strings.TrimSpace(secret) == "" {
			return Config{}, ConfigError{Message: "TONKAGO_CAPTCHA_PROVIDER needs TONKAGO_CAPTCHA_SITE_KEY and TONKAGO_CAPTCHA_SECRET"}
		}
		minScore := 0.5
		if raw, err := optionalEnv("TONKAGO_CAPTCHA_MIN_SCORE", ""); err != nil {
			return Config{}, err
		} else if raw != "" {
			parsed, parseErr := strconv.ParseFloat(strings.TrimSpace(raw), 64)
			if parseErr != nil || parsed <= 0 || parsed > 1 {
				return Config{}, ConfigError{Message: "TONKAGO_CAPTCHA_MIN_SCORE must be a number between 0 and 1"}
			}
			minScore = parsed
		}
		config.Captcha = CaptchaConfig{Provider: captchaProvider, SiteKey: strings.TrimSpace(siteKey), Secret: strings.TrimSpace(secret), MinScore: minScore}
	}
	proxies, err := optionalEnv("TONKAGO_TRUSTED_PROXIES", "")
	if err != nil {
		return Config{}, err
	}
	for _, value := range splitOrigins(proxies) {
		prefix, parseErr := netip.ParsePrefix(value)
		if parseErr != nil {
			return Config{}, ConfigError{Message: "TONKAGO_TRUSTED_PROXIES must contain CIDR prefixes"}
		}
		config.TrustedProxies = append(config.TrustedProxies, prefix.Masked())
	}
	if config.ThemesDir, err = optionalEnv("TONKAGO_THEMES_DIR", filepath.Join(dataDir, "templates")); err != nil {
		return Config{}, err
	}
	if config.BricksDir, err = optionalEnv("TONKAGO_BRICKS_DIR", filepath.Join(dataDir, "bricks")); err != nil {
		return Config{}, err
	}
	if config.EditablesDir, err = optionalEnv("TONKAGO_EDITABLES_DIR", filepath.Join(dataDir, "editables")); err != nil {
		return Config{}, err
	}
	if config.CacheURL, err = optionalEnv("TONKAGO_CACHE_URL", ""); err != nil {
		return Config{}, err
	}
	// Public scheme for URL building without a request context
	// (sitemap, mail content, canonical links): the URLs service
	// answers absolute URLs with it.
	if config.PublicScheme, err = optionalEnv("TONKAGO_PUBLIC_SCHEME", "https"); err != nil {
		return Config{}, err
	}
	if config.SMTPHost, err = optionalEnv("TONKAGO_SMTP_HOST", ""); err != nil {
		return Config{}, err
	}
	if config.SMTPPort, err = parseNonNegativeIntEnv("TONKAGO_SMTP_PORT", 587); err != nil {
		return Config{}, err
	}
	if config.SMTPUsername, err = optionalEnv("TONKAGO_SMTP_USERNAME", ""); err != nil {
		return Config{}, err
	}
	if config.SMTPPassword, err = optionalEnv("TONKAGO_SMTP_PASSWORD", ""); err != nil {
		return Config{}, err
	}
	if config.SMTPFrom, err = optionalEnv("TONKAGO_SMTP_FROM", ""); err != nil {
		return Config{}, err
	}
	if config.SMTPRequireTLS, err = parseBoolEnv("TONKAGO_SMTP_REQUIRE_TLS", true); err != nil {
		return Config{}, err
	}
	if config.MailDebugTo, err = optionalEnv("TONKAGO_MAIL_DEBUG_TO", ""); err != nil {
		return Config{}, err
	}
	newsletterLimit, err := parseNonNegativeIntEnv("TONKAGO_NEWSLETTER_HOURLY_LIMIT", 60)
	if err != nil {
		return Config{}, err
	}
	if newsletterLimit >= math.MaxInt32 || newsletterLimit > 3_600_000 {
		return Config{}, ConfigError{Message: "TONKAGO_NEWSLETTER_HOURLY_LIMIT is too large"}
	}
	config.NewsletterHourlyLimit = int32(newsletterLimit)
	if config.SSRCacheTTL, err = parseNonNegativeIntEnv("TONKAGO_SSR_CACHE_TTL", 300); err != nil {
		return Config{}, err
	}
	if config.SearchURL, err = optionalEnv("TONKAGO_SEARCH_URL", ""); err != nil {
		return Config{}, err
	}
	if config.OIDCIssuer, err = optionalEnv("TONKAGO_OIDC_ISSUER", ""); err != nil {
		return Config{}, err
	}
	if config.OIDCClientID, err = optionalEnv("TONKAGO_OIDC_CLIENT_ID", ""); err != nil {
		return Config{}, err
	}
	if config.OIDCClientSecret, err = optionalEnv("TONKAGO_OIDC_CLIENT_SECRET", ""); err != nil {
		return Config{}, err
	}
	if config.OIDCProviderKey, err = optionalEnv("TONKAGO_OIDC_PROVIDER_KEY", ""); err != nil {
		return Config{}, err
	}
	if config.OIDCAllowEmailJIT, err = parseBoolEnv("TONKAGO_OIDC_ALLOW_EMAIL_JIT", true); err != nil {
		return Config{}, err
	}
	if config.PasswordLoginDisabled, err = parseBoolEnv("TONKAGO_PASSWORD_LOGIN_DISABLED", false); err != nil {
		return Config{}, err
	}
	if config.WebAuthnRPID, err = optionalEnv("TONKAGO_WEBAUTHN_RP_ID", ""); err != nil {
		return Config{}, err
	}
	if config.WebAuthnRPOrigin, err = optionalEnv("TONKAGO_WEBAUTHN_RP_ORIGIN", ""); err != nil {
		return Config{}, err
	}
	if config.WebAuthnRPName, err = optionalEnv("TONKAGO_WEBAUTHN_RP_NAME", "TonkaGo Studio"); err != nil {
		return Config{}, err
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
	if config.WorkflowsFile, err = optionalEnv("TONKAGO_WORKFLOWS_FILE", filepath.Join(dataDir, "config", "workflows.json")); err != nil {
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

// TemplatesDir is the active theme directory inside the data dir (the
// default for TONKAGO_THEMES_DIR).
func (c Config) TemplatesDir() string {
	return filepath.Join(c.DataDir, "templates")
}

// StaticDir is the directory for user static assets (persistent volume).
func (c Config) StaticDir() string {
	return filepath.Join(c.DataDir, "static")
}

// StorageDir is the directory for uploaded files (persistent volume).
func (c Config) StorageDir() string {
	return filepath.Join(c.DataDir, "storage")
}

// CacheDir is the directory for the local (in-process) file cache.
func (c Config) CacheDir() string {
	return filepath.Join(c.DataDir, "cache")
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
		c.CacheDir(),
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

func parseNonNegativeIntEnv(key string, fallback int) (int, error) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 {
		return 0, ConfigError{Message: key + " must be a non-negative integer"}
	}
	return parsed, nil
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

// versionsEnvKeys maps the retention ENV names to their setting keys.
var versionsEnvKeys = map[string]string{
	"TONKAGO_VERSIONS_KEEP_STEPS_DOCUMENTS": "versions.keep_steps_documents",
	"TONKAGO_VERSIONS_KEEP_DAYS_DOCUMENTS":  "versions.keep_days_documents",
	"TONKAGO_VERSIONS_KEEP_STEPS_ASSETS":    "versions.keep_steps_assets",
	"TONKAGO_VERSIONS_KEEP_DAYS_ASSETS":     "versions.keep_days_assets",
	"TONKAGO_VERSIONS_KEEP_STEPS_OBJECTS":   "versions.keep_steps_objects",
	"TONKAGO_VERSIONS_KEEP_DAYS_OBJECTS":    "versions.keep_days_objects",
}

// VersionsEnvOverrides lists the explicitly set retention ENV values
// keyed by their setting keys; unset ENVs yield no override and the
// studio setting applies.
func (c Config) VersionsEnvOverrides() map[string]int {
	overrides := map[string]int{}
	for env, setting := range versionsEnvKeys {
		value, ok := os.LookupEnv(env)
		if !ok {
			continue
		}
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 {
			continue // invalid values already failed the config load
		}
		overrides[setting] = parsed
	}
	return overrides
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
