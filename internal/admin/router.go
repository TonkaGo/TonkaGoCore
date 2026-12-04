// Package admin serves the TonkaGo-Studio: the JSON API under
// /admin/api/v1 and the built React SPA under /admin (ARCHITECTURE.md
// §14). Handlers contain no business logic; rights checks live in the
// services.
package admin

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/service"
)

type PluginNavigationItem struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Icon   string `json:"icon,omitempty"`
	Parent string `json:"parent,omitempty"`
	Route  string `json:"route"`
}

type PluginRoute struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

type PluginRegistration struct {
	Key         string                 `json:"key"`
	Name        string                 `json:"name"`
	Version     string                 `json:"version"`
	Description string                 `json:"description,omitempty"`
	Navigation  []PluginNavigationItem `json:"navigation,omitempty"`
	Routes      []PluginRoute          `json:"routes,omitempty"`
	ClassKeys   []string               `json:"class_keys,omitempty"`
	BrickKeys   []string               `json:"brick_keys,omitempty"`
	Handler     http.Handler           `json:"-"`
}

// Session keys used by the handlers.
const (
	sessionUserID = "user_id"
	sessionCSRF   = "csrf_token"
)

// Router builds the admin routes wrapped in the session middleware: the
// JSON API and the built SPA for every /admin path.
func Router(state *service.AppState, templates *render.TemplateEngine, plugins ...PluginRegistration) http.Handler {
	mux := chi.NewRouter()
	mux.Mount("/admin/api/v1", WithCORS(state)(apiRouter(state, templates, plugins...)))
	for _, plugin := range plugins {
		if plugin.Handler == nil || plugin.Key == "" {
			continue
		}
		prefix := "/admin/plugins/" + plugin.Key
		protected := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if state.Sessions.GetString(r.Context(), sessionUserID) == "" {
				http.Redirect(w, r, "/admin/login", http.StatusTemporaryRedirect)
				return
			}
			plugin.Handler.ServeHTTP(w, r)
		})
		mux.Mount(prefix, protected)
	}
	spa := WithCORS(state)(SPAHandler(state.Config.AdminDistDir)).ServeHTTP
	// Every /admin path serves the built TonkaGo-Studio (history fallback).
	mux.Get("/admin", spa)
	mux.NotFound(spa)
	return state.Sessions.LoadAndSave(mux)
}

func internalError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "admin request failed", "error", err)
	http.Error(w, "internal server error", http.StatusInternalServerError)
}

func randomToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
