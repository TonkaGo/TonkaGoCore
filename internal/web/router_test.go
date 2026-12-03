package web_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/patina-cms/patina/internal/service"
	"github.com/patina-cms/patina/internal/store"
	"github.com/patina-cms/patina/internal/store/dbtest"
	"github.com/patina-cms/patina/internal/web"
)

func testState(t *testing.T, databaseURL string) *service.AppState {
	t.Helper()
	config := service.Config{
		DatabaseURL:         databaseURL,
		BindAddr:            "127.0.0.1:0",
		MaxConnections:      1,
		SessionSecret:       "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		DataDir:             "./data",
		BuiltinTemplatesDir: "templates",
	}
	// auth and sessions are nil here: the health routes do not use them.
	pool, err := store.Connect(context.Background(), databaseURL, 1)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	return service.NewAppState(config, pool, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
}

func TestHealthzReturnsOK(t *testing.T) {
	handler := web.Router(testState(t, "postgres://unused"), nil)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if body := recorder.Body.String(); body != "ok" {
		t.Fatalf("body = %q", body)
	}
}

func TestReadyzReportsDatabaseHealth(t *testing.T) {
	db := dbtest.New(t)

	// Reachable database.
	handler := web.Router(testState(t, db.URL), nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if body := recorder.Body.String(); body != "ready" {
		t.Fatalf("body = %q", body)
	}

	// Unreachable database (nothing listens on port 1).
	handler = web.Router(testState(t, "postgres://patina:patina@127.0.0.1:1/none"), nil)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", recorder.Code)
	}
	if body := recorder.Body.String(); body != "not ready" {
		t.Fatalf("body = %q", body)
	}
}
