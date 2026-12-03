// Package admin serves the Patina-Studio: the JSON API under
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

	"github.com/patina-cms/patina/internal/render"
	"github.com/patina-cms/patina/internal/service"
)

// Session keys used by the handlers.
const (
	sessionUserID = "user_id"
	sessionCSRF   = "csrf_token"
)

// Router builds the admin routes wrapped in the session middleware: the
// JSON API and the built SPA for every /admin path.
func Router(state *service.AppState, templates *render.TemplateEngine) http.Handler {
	mux := chi.NewRouter()
	mux.Mount("/admin/api/v1", WithCORS(state)(apiRouter(state, templates)))
	spa := WithCORS(state)(SPAHandler(state.Config.AdminDistDir)).ServeHTTP
	// Every /admin path serves the built Patina-Studio (history fallback).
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
