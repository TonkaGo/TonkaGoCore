// Package admin serves the TonkaGo-Studio: the JSON API under
// /admin/api/v1 and the built React SPA under /admin (ARCHITECTURE.md
// §14). Handlers contain no business logic; rights checks live in the
// services.
package admin

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"github.com/tonkago/tonkago/internal/bundleaccess"
	"log/slog"
	"net/http"
	"path"

	"github.com/go-chi/chi/v5"
	"github.com/tonkago/tonkago/internal/httpsec"

	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/service"
)

type PluginNavigationItem struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Icon    string `json:"icon,omitempty"`
	Parent  string `json:"parent,omitempty"`
	Route   string `json:"route"`
	Sidebar bool   `json:"sidebar,omitempty"`
	Group   string `json:"group,omitempty"`
}

type PluginRoute struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

type PluginRegistration struct {
	Key          string                 `json:"key"`
	Name         string                 `json:"name"`
	Version      string                 `json:"version"`
	Description  string                 `json:"description,omitempty"`
	Navigation   []PluginNavigationItem `json:"navigation,omitempty"`
	Routes       []PluginRoute          `json:"routes,omitempty"`
	ClassKeys    []string               `json:"class_keys,omitempty"`
	BrickKeys    []string               `json:"brick_keys,omitempty"`
	Permissions  []string               `json:"permissions,omitempty"`
	StudioModule string                 `json:"studio_module,omitempty"`
	Handler      http.Handler           `json:"-"`
	// IntegrationJS, when set, is served by the host itself at
	// StudioModule (generated declarative module, tonkago
	// IntegrationProvider) instead of delegating to the bundle
	// handler — bundle code never supplies this text.
	IntegrationJS string `json:"-"`
	// RichTextEndpoints are the declared WYSIWYG action endpoints
	// (relative to the plugin prefix). Their JSON "text" answer is
	// sanitized by the host before it reaches the studio editor.
	RichTextEndpoints []string `json:"-"`
}

// Session keys used by the handlers.
const (
	sessionUserID        = "user_id"
	sessionPasswordStamp = "password_stamp"
	sessionCSRF          = "csrf_token"
)

// Router builds the admin routes wrapped in the session middleware: the
// JSON API and the built SPA for every /admin path.
func Router(state *service.AppState, themes *render.ThemeResolver, plugins ...PluginRegistration) http.Handler {
	mux := chi.NewRouter()
	mux.Mount("/admin/api/v1", WithCORS(state)(apiRouter(state, themes, plugins...)))
	for _, plugin := range plugins {
		if plugin.Handler == nil || plugin.Key == "" {
			continue
		}
		prefix := "/admin/plugins/" + plugin.Key
		protected := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID := state.Sessions.GetInt64(r.Context(), sessionUserID)
			if userID == 0 {
				http.Redirect(w, r, "/admin/login", http.StatusTemporaryRedirect)
				return
			}
			stamp := state.Sessions.GetString(r.Context(), sessionPasswordStamp)
			current, hashErr := state.Auth.PasswordHashOf(r.Context(), userID)
			if stamp == "" || hashErr != nil || current != stamp {
				_ = state.Sessions.Destroy(r.Context())
				http.Redirect(w, r, "/admin/login", http.StatusTemporaryRedirect)
				return
			}
			// State-changing plugin requests need the CSRF header, the
			// same way the JSON API enforces it.
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
			default:
				expected := state.Sessions.GetString(r.Context(), sessionCSRF)
				if expected == "" || subtle.ConstantTimeCompare([]byte(expected), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
					http.Error(w, "CSRF-Token fehlt oder ist ungültig.", http.StatusForbidden)
					return
				}
			}
			// Manifest permissions: every listed global permission key
			// must be granted to the session user (empty list = open to
			// every logged-in user).
			access, err := state.Auth.Access(r.Context(), userID)
			if err != nil {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			if len(plugin.Permissions) > 0 && !access.HasAllPermissions(plugin.Permissions) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			// Plugin pages render HTML inside the studio: same-origin
			// framing only.
			w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
			// Generated declarative integration module: served by
			// the host behind the same guard (session + stamp +
			// CSRF for writes + manifest permissions), never by
			// bundle handler code.
			if plugin.IntegrationJS != "" && plugin.StudioModule != "" && r.URL.Path == prefix+plugin.StudioModule {
				w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				_, _ = w.Write([]byte(plugin.IntegrationJS))
				return
			}
			// The bundle reads the caller through host.AccessFromRequest:
			// the resolved rights of this session user, never a
			// self-declared identity.
			bundleRequest := r.WithContext(bundleaccess.WithRequest(r.Context(), bundleaccess.FromUser(access)))
			for _, endpoint := range plugin.RichTextEndpoints {
				// Cleaned comparison: //x, /x/ or /./x must not slip past
				// the sanitizer to a bundle router that normalizes them.
				if path.Clean(r.URL.Path) == path.Clean(prefix+endpoint) {
					serveSanitizedRichTextAction(w, bundleRequest, plugin.Handler)
					return
				}
			}
			plugin.Handler.ServeHTTP(w, bundleRequest)
		})
		mux.Handle(prefix, protected)
		mux.Handle(prefix+"/*", protected)
	}
	spa := WithCORS(state)(SPAHandler(state.Config.AdminDistDir)).ServeHTTP
	// Every /admin path serves the built TonkaGo-Studio (history fallback).
	mux.Get("/admin", spa)
	mux.NotFound(spa)
	// Baseline headers; the studio preview frames same-origin pages, so the
	// frame policy stays with the handlers (no default here).
	return httpsec.Headers("")(state.Sessions.LoadAndSave(mux))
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
