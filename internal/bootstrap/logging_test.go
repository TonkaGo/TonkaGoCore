package bootstrap

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

type databaseError struct{ error }

func (databaseError) SQLState() string { return "23505" }

// Every further handler, such as the error log, sees cleaned records only.
func TestFurtherHandlersGetCleanRecords(t *testing.T) {
	var out, second bytes.Buffer
	logger := ServerLogger(&out, slog.LevelError+8, slog.NewTextHandler(&second, nil))
	const marker = "PRIVATE_VALUE"
	cause := databaseError{errors.New(marker)}
	logger.With("cookie", marker, "bundle", "shop").Error("admin request failed",
		"error", fmt.Errorf("save %s: %w", marker, cause), "route", "PUT /admin/api/v1/documents/{id}", "password", marker)
	logger.Error("admin request failed", "route", "GET /x?token="+marker)
	logger.Error("something else", "route", "GET /"+marker)
	if out.Len() != 0 || strings.Contains(second.String(), marker) {
		t.Fatalf("log %q, further handler %q", out.String(), second.String())
	}
	for _, want := range []string{"bundle=shop", "error_type=bootstrap.databaseError", "error_code=23505", `route="PUT /admin/api/v1/documents/{id}"`} {
		if !strings.Contains(second.String(), want) {
			t.Errorf("missing %s in %s", want, second.String())
		}
	}
}

func TestServerLogPrivacy(t *testing.T) {
	var out bytes.Buffer
	logger := ServerLogger(&out, slog.LevelInfo)
	const marker = "PRIVATE_VALUE"
	logger.With("cookie", marker, "document", int64(13)).Error("operation failed",
		"error", errors.New("postgres://user:"+marker+"@db"),
		"panic", marker, "password", marker, "api_key", marker, "authorization", marker,
		"prompt", marker, "session", marker, "form", marker, "url", "https://site/?token="+marker,
		"user", marker, "pin", 123456, "bundle", "newsletter", "campaign", 42,
		slog.Group("request", "id", 123456, "body", marker))
	logger.WithGroup(marker).With("event", marker).Info("nested", "bundle", marker)
	logger.Info("bundle system write", "reason", "shop: shop forms", "bundle", "shop", "operation", "save", "id", 8)
	logger.Debug("hidden debug message")
	HTTPErrorLog(logger).Print("panic: " + marker)
	text := out.String()
	for _, forbidden := range []string{marker, "123456", "hidden debug message", "postgres://"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("unsafe output: %s", text)
		}
	}
	for _, required := range []string{"operation failed", "shop: shop forms", "document=13", "bundle=newsletter", "campaign=42", "error_type=", "HTTP server diagnostic"} {
		if !strings.Contains(text, required) {
			t.Errorf("missing %s in %s", required, text)
		}
	}
}
