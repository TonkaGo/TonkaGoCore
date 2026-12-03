package service

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func clearPatinaEnv(t *testing.T) {
	t.Helper()
	for _, env := range os.Environ() {
		if strings.HasPrefix(env, "PATINA_") {
			key, _, _ := strings.Cut(env, "=")
			_ = os.Unsetenv(key)
		}
	}
}

func TestDatabaseConfigRequiresURL(t *testing.T) {
	clearPatinaEnv(t)
	_, err := LoadDatabaseConfig()
	var configErr ConfigError
	if !errors.As(err, &configErr) || !strings.Contains(configErr.Message, "PATINA_DATABASE_URL is required") {
		t.Fatalf("err = %v", err)
	}

	t.Setenv("PATINA_DATABASE_URL", "postgres://localhost/test")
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

	t.Setenv("PATINA_DB_MAX_CONNECTIONS", "25")
	config, err = LoadDatabaseConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if config.MaxConnections != 25 {
		t.Fatalf("max connections = %d, want 25", config.MaxConnections)
	}

	t.Setenv("PATINA_DB_MAX_CONNECTIONS", "many")
	_, err = LoadDatabaseConfig()
	if !errors.As(err, &configErr) || !strings.Contains(configErr.Message, "PATINA_DB_MAX_CONNECTIONS must be a positive integer") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	clearPatinaEnv(t)
	t.Setenv("PATINA_DATABASE_URL", "postgres://localhost/test")
	t.Setenv("PATINA_SESSION_SECRET", strings.Repeat("s", 64))

	config, err := LoadConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if config.BindAddr != "0.0.0.0:8080" {
		t.Fatalf("bind addr = %q", config.BindAddr)
	}
	if !config.CookieSecure {
		t.Fatal("cookie secure must default to true")
	}
	if config.DataDir != "./data" {
		t.Fatalf("data dir = %q", config.DataDir)
	}
	if config.BuiltinTemplatesDir != "templates" {
		t.Fatalf("builtin templates dir = %q", config.BuiltinTemplatesDir)
	}
	if config.LogFilter != "info,patina=debug" {
		t.Fatalf("log filter = %q", config.LogFilter)
	}
	if config.TemplatesDir() != filepath.Join("./data", "templates") {
		t.Fatalf("templates dir = %q", config.TemplatesDir())
	}
}

func TestSessionSecretIsChecked(t *testing.T) {
	clearPatinaEnv(t)
	t.Setenv("PATINA_DATABASE_URL", "postgres://localhost/test")

	_, err := LoadConfig()
	var configErr ConfigError
	if !errors.As(err, &configErr) || !strings.Contains(configErr.Message, "PATINA_SESSION_SECRET is required") {
		t.Fatalf("err = %v", err)
	}

	t.Setenv("PATINA_SESSION_SECRET", "too-short")
	_, err = LoadConfig()
	if !errors.As(err, &configErr) || !strings.Contains(configErr.Message, "PATINA_SESSION_SECRET must be at least 64 characters") {
		t.Fatalf("err = %v", err)
	}
}

func TestCookieSecureIsParsed(t *testing.T) {
	clearPatinaEnv(t)
	t.Setenv("PATINA_DATABASE_URL", "postgres://localhost/test")
	t.Setenv("PATINA_SESSION_SECRET", strings.Repeat("s", 64))

	t.Setenv("PATINA_COOKIE_SECURE", "no")
	config, err := LoadConfig()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if config.CookieSecure {
		t.Fatal("cookie secure must be false")
	}

	t.Setenv("PATINA_COOKIE_SECURE", "maybe")
	_, err = LoadConfig()
	var configErr ConfigError
	if !errors.As(err, &configErr) || !strings.Contains(configErr.Message, "PATINA_COOKIE_SECURE must be a boolean") {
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
