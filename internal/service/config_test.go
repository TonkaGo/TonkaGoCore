package service

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func clearTonkaGoEnv(t *testing.T) {
	t.Helper()
	for _, env := range os.Environ() {
		if strings.HasPrefix(env, "TONKAGO_") {
			key, _, _ := strings.Cut(env, "=")
			_ = os.Unsetenv(key)
		}
	}
}

func TestDatabaseConfigRequiresURL(t *testing.T) {
	clearTonkaGoEnv(t)
	_, err := LoadDatabaseConfig()
	var configErr ConfigError
	if !errors.As(err, &configErr) || !strings.Contains(configErr.Message, "TONKAGO_DATABASE_URL is required") {
		t.Fatalf("err = %v", err)
	}

	t.Setenv("TONKAGO_DATABASE_URL", "postgres://localhost/test")
	config, err := LoadDatabaseConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if config.URL != "postgres://localhost/test" {
		t.Fatalf("url = %q", config.URL)
	}
	if config.MaxConnections != 10 {
		t.Fatalf("max connections = %d, want default 10", config.MaxConnections)
	}

	t.Setenv("TONKAGO_DB_MAX_CONNECTIONS", "25")
	config, err = LoadDatabaseConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if config.MaxConnections != 25 {
		t.Fatalf("max connections = %d, want 25", config.MaxConnections)
	}

	t.Setenv("TONKAGO_DB_MAX_CONNECTIONS", "many")
	_, err = LoadDatabaseConfig()
	if !errors.As(err, &configErr) || !strings.Contains(configErr.Message, "TONKAGO_DB_MAX_CONNECTIONS must be a positive integer") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	clearTonkaGoEnv(t)
	t.Setenv("TONKAGO_DATABASE_URL", "postgres://localhost/test")
	t.Setenv("TONKAGO_SESSION_SECRET", strings.Repeat("s", 64))

	config, err := LoadConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if config.BindAddr != "0.0.0.0:8080" {
		t.Fatalf("bind addr = %q", config.BindAddr)
	}
	if config.FormRateLimit != 10 || config.FormRateWindow != 60 || len(config.TrustedProxies) != 0 {
		t.Fatalf("form security defaults: %d / %d, proxies %v", config.FormRateLimit, config.FormRateWindow, config.TrustedProxies)
	}
	if !config.CookieSecure {
		t.Fatal("cookie secure must default to true")
	}
	if config.DataDir != "./var" {
		t.Fatalf("data dir = %q", config.DataDir)
	}
	if config.ThemesDir != filepath.Join("./var", "templates") {
		t.Fatalf("themes dir = %q", config.ThemesDir)
	}
	if config.BricksDir != filepath.Join("./var", "bricks") {
		t.Fatalf("bricks dir = %q", config.BricksDir)
	}
	if config.EditablesDir != filepath.Join("./var", "editables") {
		t.Fatalf("editables dir = %q", config.EditablesDir)
	}
	if config.CacheURL != "" {
		t.Fatalf("cache url = %q", config.CacheURL)
	}
	if config.LogFilter != "info,tonkago=debug" {
		t.Fatalf("log filter = %q", config.LogFilter)
	}
	if config.VersionsKeepStepsDocuments != 10 || config.VersionsKeepDaysDocuments != 30 ||
		config.VersionsKeepStepsAssets != 10 || config.VersionsKeepDaysAssets != 30 ||
		config.VersionsKeepStepsObjects != 10 || config.VersionsKeepDaysObjects != 30 {
		t.Fatalf("version retention defaults: %+v", config)
	}
	if config.TemplatesDir() != filepath.Join("./var", "templates") {
		t.Fatalf("templates dir = %q", config.TemplatesDir())
	}
	if config.StorageDir() != filepath.Join("./var", "storage") {
		t.Fatalf("storage dir = %q", config.StorageDir())
	}
}

func TestFormSecurityConfig(t *testing.T) {
	clearTonkaGoEnv(t)
	t.Setenv("TONKAGO_DATABASE_URL", "postgres://localhost/test")
	t.Setenv("TONKAGO_SESSION_SECRET", strings.Repeat("s", 64))
	t.Setenv("TONKAGO_FORM_RATE_LIMIT", "12")
	t.Setenv("TONKAGO_FORM_RATE_WINDOW_SECONDS", "90")
	t.Setenv("TONKAGO_TRUSTED_PROXIES", "10.0.0.1/8,2001:db8::/32")
	config, err := LoadConfig()
	if err != nil || config.FormRateLimit != 12 || config.FormRateWindow != 90 || len(config.TrustedProxies) != 2 || config.TrustedProxies[0].String() != "10.0.0.0/8" {
		t.Fatalf("form config = %+v, error %v", config, err)
	}
	t.Setenv("TONKAGO_TRUSTED_PROXIES", "not-a-cidr")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("invalid trusted proxy accepted")
	}
}

func TestSessionSecretIsChecked(t *testing.T) {
	clearTonkaGoEnv(t)
	t.Setenv("TONKAGO_DATABASE_URL", "postgres://localhost/test")

	_, err := LoadConfig()
	var configErr ConfigError
	if !errors.As(err, &configErr) || !strings.Contains(configErr.Message, "TONKAGO_SESSION_SECRET is required") {
		t.Fatalf("err = %v", err)
	}

	t.Setenv("TONKAGO_SESSION_SECRET", "too-short")
	_, err = LoadConfig()
	if !errors.As(err, &configErr) || !strings.Contains(configErr.Message, "TONKAGO_SESSION_SECRET must be at least 64 characters") {
		t.Fatalf("err = %v", err)
	}

	// The published example secret passes the length check but
	// must still be rejected.
	t.Setenv("TONKAGO_SESSION_SECRET", strings.Repeat("change-me-", 8))
	_, err = LoadConfig()
	if !errors.As(err, &configErr) || !strings.Contains(configErr.Message, "TONKAGO_SESSION_SECRET") {
		t.Fatalf("err = %v", err)
	}
}

func TestCookieSecureIsParsed(t *testing.T) {
	clearTonkaGoEnv(t)
	t.Setenv("TONKAGO_DATABASE_URL", "postgres://localhost/test")
	t.Setenv("TONKAGO_SESSION_SECRET", strings.Repeat("s", 64))

	t.Setenv("TONKAGO_COOKIE_SECURE", "no")
	config, err := LoadConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if config.CookieSecure {
		t.Fatal("cookie secure must be false")
	}

	t.Setenv("TONKAGO_COOKIE_SECURE", "maybe")
	_, err = LoadConfig()
	var configErr ConfigError
	if !errors.As(err, &configErr) || !strings.Contains(configErr.Message, "TONKAGO_COOKIE_SECURE must be a boolean") {
		t.Fatalf("err = %v", err)
	}
}

func TestVersionRetentionIsConfigurable(t *testing.T) {
	clearTonkaGoEnv(t)
	t.Setenv("TONKAGO_DATABASE_URL", "postgres://localhost/test")
	t.Setenv("TONKAGO_SESSION_SECRET", strings.Repeat("s", 64))
	t.Setenv("TONKAGO_VERSIONS_KEEP_STEPS_DOCUMENTS", "5")
	t.Setenv("TONKAGO_VERSIONS_KEEP_DAYS_DOCUMENTS", "14")
	t.Setenv("TONKAGO_VERSIONS_KEEP_STEPS_ASSETS", "20")
	t.Setenv("TONKAGO_VERSIONS_KEEP_DAYS_ASSETS", "90")
	t.Setenv("TONKAGO_VERSIONS_KEEP_STEPS_OBJECTS", "3")
	t.Setenv("TONKAGO_VERSIONS_KEEP_DAYS_OBJECTS", "7")

	config, err := LoadConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if config.VersionsKeepStepsDocuments != 5 || config.VersionsKeepDaysDocuments != 14 ||
		config.VersionsKeepStepsAssets != 20 || config.VersionsKeepDaysAssets != 90 ||
		config.VersionsKeepStepsObjects != 3 || config.VersionsKeepDaysObjects != 7 {
		t.Fatalf("version retention: %+v", config)
	}

	t.Setenv("TONKAGO_VERSIONS_KEEP_STEPS_OBJECTS", "0")
	_, err = LoadConfig()
	var configErr ConfigError
	if !errors.As(err, &configErr) || !strings.Contains(configErr.Message, "TONKAGO_VERSIONS_KEEP_STEPS_OBJECTS must be a positive integer") {
		t.Fatalf("err = %v", err)
	}
}

func TestCORSAndStudioDistAreConfigurable(t *testing.T) {
	clearTonkaGoEnv(t)
	t.Setenv("TONKAGO_DATABASE_URL", "postgres://localhost/test")
	t.Setenv("TONKAGO_SESSION_SECRET", strings.Repeat("s", 64))
	t.Setenv("TONKAGO_CORS_ALLOWED_ORIGINS", " http://localhost:5173, https://studio.example.com ")
	t.Setenv("TONKAGO_ADMIN_DIST_DIR", "/app/admin-dist")

	config, err := LoadConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(config.AllowedOrigins) != 2 ||
		config.AllowedOrigins[0] != "http://localhost:5173" ||
		config.AllowedOrigins[1] != "https://studio.example.com" {
		t.Fatalf("allowed origins = %v", config.AllowedOrigins)
	}
	if config.AdminDistDir != "/app/admin-dist" {
		t.Fatalf("admin dist dir = %q", config.AdminDistDir)
	}

	t.Setenv("TONKAGO_CORS_ALLOWED_ORIGINS", "")
	empty, err := LoadConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if empty.AllowedOrigins != nil {
		t.Fatalf("empty origins = %v", empty.AllowedOrigins)
	}
}

func TestNewsletterHourlyLimitIsConfigurable(t *testing.T) {
	clearTonkaGoEnv(t)
	t.Setenv("TONKAGO_DATABASE_URL", "postgres://localhost/test")
	t.Setenv("TONKAGO_SESSION_SECRET", strings.Repeat("s", 64))

	config, err := LoadConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if config.NewsletterHourlyLimit != 60 {
		t.Fatalf("newsletter limit default = %d, want 60", config.NewsletterHourlyLimit)
	}

	t.Setenv("TONKAGO_NEWSLETTER_HOURLY_LIMIT", "120")
	config, err = LoadConfig()
	if err != nil || config.NewsletterHourlyLimit != 120 {
		t.Fatalf("newsletter limit = %d, %v", config.NewsletterHourlyLimit, err)
	}

	t.Setenv("TONKAGO_NEWSLETTER_HOURLY_LIMIT", "0")
	config, err = LoadConfig()
	if err != nil || config.NewsletterHourlyLimit != 0 {
		t.Fatalf("disabled newsletter limit = %d, %v", config.NewsletterHourlyLimit, err)
	}

	t.Setenv("TONKAGO_NEWSLETTER_HOURLY_LIMIT", "seven")
	_, err = LoadConfig()
	var configErr ConfigError
	if !errors.As(err, &configErr) || !strings.Contains(configErr.Message, "TONKAGO_NEWSLETTER_HOURLY_LIMIT") {
		t.Fatalf("err = %v", err)
	}

	t.Setenv("TONKAGO_NEWSLETTER_HOURLY_LIMIT", "3600001")
	_, err = LoadConfig()
	if !errors.As(err, &configErr) || !strings.Contains(configErr.Message, "TONKAGO_NEWSLETTER_HOURLY_LIMIT is too large") {
		t.Fatalf("err = %v", err)
	}
}

func TestEnsureDataDirsCreatesDirectories(t *testing.T) {
	dataDir := t.TempDir()
	config := Config{DataDir: dataDir}
	if err := config.EnsureDataDirs(); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	for _, dir := range []string{"templates", "static", "storage", "extensions"} {
		if info, err := os.Stat(filepath.Join(dataDir, dir)); err != nil || !info.IsDir() {
			t.Fatalf("directory %s must exist: %v", dir, err)
		}
	}
}
