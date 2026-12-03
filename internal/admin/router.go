// Package admin holds the admin UI: login, logout and dashboard
// (ARCHITECTURE.md §14). Handlers contain no business logic; rights
// checks live in the services.
package admin

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/alexedwards/scs/v2"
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
// JSON API under /admin/api/v1, (until the Patina-Studio covers all
// features) the legacy server-rendered pages, and the built SPA for every
// other /admin path.
func Router(state *service.AppState, templates *render.TemplateEngine) http.Handler {
	mux := chi.NewRouter()
	mux.Mount("/admin/api/v1", WithCORS(state)(apiRouter(state)))
	mux.Get("/admin/login", loginForm(state, templates))
	mux.Post("/admin/login", login(state, templates))
	mux.Post("/admin/logout", logout(state))
	mux.Get("/admin", dashboard(state, templates))
	mux.Get("/admin/objects", objectsList(state, templates))
	mux.Post("/admin/objects", objectsCreate(state, templates))
	mux.Get("/admin/objects/{id}", objectForm(state, templates))
	mux.Post("/admin/objects/{id}/save", objectSave(state, templates))
	mux.Post("/admin/objects/{id}/publish", objectPublish(state))
	mux.Post("/admin/objects/{id}/unpublish", objectUnpublish(state))
	mux.Post("/admin/objects/{id}/restore", objectRestore(state))
	mux.Post("/admin/objects/{id}/delete", objectDelete(state))
	mux.Get("/admin/classes", classesList(state, templates))
	mux.Post("/admin/classes", classesCreate(state, templates))
	mux.Get("/admin/classes/{id}", classForm(state, templates))
	mux.Post("/admin/classes/{id}", classUpdate(state))
	mux.Post("/admin/classes/{id}/delete", classDelete(state))
	// Every /admin path without a server-rendered route serves the built
	// Patina-Studio (history fallback).
	mux.NotFound(WithCORS(state)(SPAHandler(state.Config.AdminDistDir)).ServeHTTP)
	return state.Sessions.LoadAndSave(mux)
}

// csrfOK validates the form CSRF token; it answers 403 on mismatch.
func csrfOK(state *service.AppState, w http.ResponseWriter, r *http.Request) bool {
	expected := state.Sessions.GetString(r.Context(), sessionCSRF)
	if expected == "" || subtle.ConstantTimeCompare([]byte(expected), []byte(r.PostFormValue("csrf_token"))) != 1 {
		w.WriteHeader(http.StatusForbidden)
		return false
	}
	return true
}

// parseID reads the {id} URL parameter; it answers 404 on garbage.
func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id < 1 {
		http.NotFound(w, r)
		return 0, false
	}
	return id, true
}

func internalError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "admin request failed", "error", err)
	http.Error(w, "internal server error", http.StatusInternalServerError)
}

func redirect(w http.ResponseWriter, r *http.Request, location string) {
	http.Redirect(w, r, location, http.StatusSeeOther)
}

func loginForm(state *service.AppState, templates *render.TemplateEngine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if state.Sessions.Exists(r.Context(), sessionUserID) {
			redirect(w, r, "/admin")
			return
		}
		data := map[string]any{
			"CSRFToken": csrfToken(w, state.Sessions, r),
			"Error":     "",
			"Username":  "",
		}
		renderTemplate(w, r, templates, "admin/login.html", data, http.StatusOK)
	}
}

func login(state *service.AppState, templates *render.TemplateEngine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		expected := state.Sessions.GetString(r.Context(), sessionCSRF)
		if err := r.ParseForm(); err != nil {
			internalError(w, r, err)
			return
		}
		if expected == "" || subtle.ConstantTimeCompare([]byte(expected), []byte(r.PostFormValue("csrf_token"))) != 1 {
			w.WriteHeader(http.StatusForbidden)
			return
		}

		user, err := state.Auth.Login(r.Context(), r.PostFormValue("username"), r.PostFormValue("password"))
		if errors.Is(err, service.ErrInvalidCredentials) || errors.Is(err, service.ErrInactiveUser) {
			data := map[string]any{
				"CSRFToken": expected,
				"Error":     "Ungültige Zugangsdaten.",
				"Username":  r.PostFormValue("username"),
			}
			renderTemplate(w, r, templates, "admin/login.html", data, http.StatusUnauthorized)
			return
		}
		if err != nil {
			internalError(w, r, err)
			return
		}

		if err := state.Sessions.RenewToken(r.Context()); err != nil {
			internalError(w, r, err)
			return
		}
		token, err := randomToken()
		if err != nil {
			internalError(w, r, err)
			return
		}
		state.Sessions.Put(r.Context(), sessionUserID, user.ID)
		state.Sessions.Put(r.Context(), sessionCSRF, token)
		redirect(w, r, "/admin")
	}
}

func logout(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		expected := state.Sessions.GetString(r.Context(), sessionCSRF)
		if err := r.ParseForm(); err != nil {
			internalError(w, r, err)
			return
		}
		if expected == "" || subtle.ConstantTimeCompare([]byte(expected), []byte(r.PostFormValue("csrf_token"))) != 1 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if err := state.Sessions.Destroy(r.Context()); err != nil {
			internalError(w, r, err)
			return
		}
		redirect(w, r, "/admin/login")
	}
}

func dashboard(state *service.AppState, templates *render.TemplateEngine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !state.Sessions.Exists(r.Context(), sessionUserID) {
			redirect(w, r, "/admin/login")
			return
		}
		userID := state.Sessions.GetInt64(r.Context(), sessionUserID)
		user, err := state.Auth.FindUser(r.Context(), userID)
		if err != nil {
			internalError(w, r, err)
			return
		}
		if user == nil {
			if err := state.Sessions.Destroy(r.Context()); err != nil {
				internalError(w, r, err)
				return
			}
			redirect(w, r, "/admin/login")
			return
		}
		data := map[string]any{
			"Username":    user.Username,
			"DisplayName": user.DisplayName,
			"CSRFToken":   csrfToken(w, state.Sessions, r),
		}
		renderTemplate(w, r, templates, "admin/dashboard.html", data, http.StatusOK)
	}
}

func csrfToken(w http.ResponseWriter, sessions *scs.SessionManager, r *http.Request) string {
	if sessions.Exists(r.Context(), sessionCSRF) {
		return sessions.GetString(r.Context(), sessionCSRF)
	}
	token, err := randomToken()
	if err != nil {
		internalError(w, r, err)
		return ""
	}
	sessions.Put(r.Context(), sessionCSRF, token)
	return token
}

func randomToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

func renderTemplate(w http.ResponseWriter, r *http.Request, templates *render.TemplateEngine, name string, data map[string]any, status int) {
	html, err := templates.Render(name, data)
	if err != nil {
		internalError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(html))
}
