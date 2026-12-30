// Package admin serves the TonkaGo-Studio: the JSON API under
// /admin/api/v1 and the built React SPA under /admin (ARCHITECTURE.md
// §14). Handlers contain no business logic; rights checks live in the
// services.
package admin

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"sync"

	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/httpsec"
	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/messages"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

type PluginNavigationItem struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// PageLabel names the page of an entry that is also a menu group.
	PageLabel string `json:"page_label,omitempty"`
	Icon      string `json:"icon,omitempty"`
	Parent    string `json:"parent,omitempty"`
	Route     string `json:"route"`
	Sidebar   bool   `json:"sidebar,omitempty"`
	Group     string `json:"group,omitempty"`
	// Permission hides the entry from users without it (/plugins
	// filters it out; the bundle endpoint checks it again). Alternatives
	// are separated by "|" (one suffices).
	Permission string `json:"permission,omitempty"`
}

// PluginPermission is one entry of a bundle's permission catalog.
type PluginPermission struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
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
	Permissions []string               `json:"permissions,omitempty"`
	// AnyPermissions: at least one of them is needed as well (empty =
	// no such requirement).
	AnyPermissions []string `json:"any_permissions,omitempty"`
	// VersionNotice is a human-readable warning when the installed core
	// or studio is older than the bundle declared it needs (MinCore /
	// MinStudio). Empty when the requirements are met. The studio shows
	// it on the plugin page; the core also logs it at startup.
	VersionNotice string `json:"version_notice,omitempty"`
	// PermissionGroup and PermissionCatalog feed the roles editor.
	PermissionGroup   string             `json:"-"`
	PermissionCatalog []PluginPermission `json:"-"`
	StudioModule      string             `json:"studio_module,omitempty"`
	Handler           http.Handler       `json:"-"`
	// NavigationVisible hides entries of the bundle (nil shows all).
	NavigationVisible func(ctx context.Context, key string) bool `json:"-"`
	// IntegrationJS, when set, is served by the host itself at
	// StudioModule (generated declarative module, tonkago
	// IntegrationProvider) instead of delegating to the bundle
	// handler — bundle code never supplies this text. It receives the
	// caller's rights, so declarations behind a permission the user
	// lacks are never delivered, and the language of the texts.
	IntegrationJS func(access core.UserAccess, translate func(string) string) string `json:"-"`
	// Translate returns a declared text in the given language (nil = the
	// bundle ships no translations).
	Translate func(language, text string) string `json:"-"`
	// RichTextEndpoints are the declared WYSIWYG action endpoints
	// (relative to the plugin prefix). Their JSON "text" answer is
	// sanitized by the host before it reaches the studio editor.
	RichTextEndpoints []string `json:"-"`
}

// Allows reports whether a user may open the plugin area: every key
// of Permissions and at least one of AnyPermissions (admins always).
func (p PluginRegistration) Allows(access core.UserAccess) bool {
	return access.HasAllPermissions(p.Permissions) && access.HasAnyPermission(p.AnyPermissions)
}

// PermissionKeys lists every permission key the plugin declares
// (requirements and catalog), for the role editor and its validation.
func (p PluginRegistration) PermissionKeys() []string {
	keys := make([]string, 0, len(p.Permissions)+len(p.AnyPermissions)+len(p.PermissionCatalog))
	keys = append(keys, p.Permissions...)
	keys = append(keys, p.AnyPermissions...)
	for _, entry := range p.PermissionCatalog {
		keys = append(keys, entry.Key)
	}
	return keys
}

// Use the ordinary Core language resolver for server-rendered Studio
// pages. Preload once per request, only when a label is actually needed.
func studioLanguage(ctx context.Context, state *service.AppState, language string) func() render.LanguageSupport {
	return sync.OnceValue(func() render.LanguageSupport {
		if state.Settings == nil {
			return render.LanguageSupport{}
		}
		base, _, _ := strings.Cut(strings.ReplaceAll(strings.ToLower(language), "_", "-"), "-")
		return render.BuildLanguageSupport([]core.Language{{Code: "en", IsDefault: true}},
			func(code string) ([]core.Translation, error) { return state.Settings.TranslationsByLanguage(ctx, code) },
			func(string) string { return "" }, base)
	})
}

func (p PluginRegistration) localized(load func() render.LanguageSupport) PluginRegistration {
	fallback := p.Translate
	p.Translate = func(language, text string) string {
		if value := load().Lookup("studio", "bundle."+p.Key+"."+text); value != "" {
			return value
		}
		if fallback != nil {
			return fallback(language, text)
		}
		return text
	}
	return p
}

// label translates one declared text of the plugin.
func (p PluginRegistration) label(language, text string) string {
	if p.Translate == nil || text == "" {
		return text
	}
	return p.Translate(language, text)
}

// userLanguage is the studio language of a user ("" when unknown: the
// declared texts are shown).
func userLanguage(ctx context.Context, state *service.AppState, userID int64) string {
	user, err := state.Auth.FindUser(ctx, userID)
	if err != nil || user == nil {
		return ""
	}
	return user.Language
}

// visibleNavigation drops the entries whose permission the user lacks or
// that the bundle hides, and translates the rest.
func (p PluginRegistration) visibleNavigation(ctx context.Context, access core.UserAccess, language string) []PluginNavigationItem {
	items := make([]PluginNavigationItem, 0, len(p.Navigation))
	for _, item := range p.Navigation {
		if !access.HasPermissionExpr(item.Permission) {
			continue
		}
		if p.NavigationVisible != nil && !p.NavigationVisible(ctx, item.Key) {
			continue
		}
		item.Label, item.PageLabel = p.label(language, item.Label), p.label(language, item.PageLabel)
		items = append(items, item)
	}
	return items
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
					http.Error(w, localize(r, "CSRF token is missing or invalid."), http.StatusForbidden)
					return
				}
			}
			// Check entry permissions before binding their site scope.
			access, err := state.Auth.Access(r.Context(), userID)
			if err != nil {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			if !plugin.Allows(access) {
				emitSecurityEvent(state, r, "security.bundle_denied", userID, map[string]any{"bundle": plugin.Key, "operation": "manifest"})
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			// The same site must satisfy every required key and at least
			// one alternative. Retain the workspace checks and allow the
			// handler to narrow the caller further for a specific action.
			for _, key := range plugin.Permissions {
				access = access.ForSitePermission(key)
			}
			access = access.ForSitePermission(plugin.AnyPermissions...)
			w.Header().Set("Cache-Control", "no-store")
			// Plugin pages render HTML inside the studio: same-origin
			// framing only.
			w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
			// Generated declarative integration module: served by
			// the host behind the same guard (session + stamp +
			// CSRF for writes + manifest permissions), never by
			// bundle handler code.
			language := userLanguage(r.Context(), state, userID)
			localized := plugin.localized(studioLanguage(r.Context(), state, language))
			// Errors of the host reach the bundles as server texts; the
			// catalog of the server covers what the bundle does not know.
			translate := func(text string) string {
				if label := localized.label(language, text); label != text {
					return label
				}
				return messages.Localize(language, text)
			}
			if plugin.IntegrationJS != nil && plugin.StudioModule != "" && r.URL.Path == prefix+plugin.StudioModule {
				w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
				_, _ = w.Write([]byte(plugin.IntegrationJS(access, translate)))
				return
			}
			// The bundle reads the caller through host.AccessFromRequest:
			// the resolved rights of this session user, never a
			// self-declared identity.
			// The studio language of the user for the bundle's own pages
			// (always set here, never taken from the client).
			r.Header.Set("X-Tonkago-Language", language)
			r = r.WithContext(bundleaccess.WithTranslator(r.Context(), translate))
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
	return httpsec.Headers("")(state.Sessions.LoadAndSave(withMessageLanguage(state)(mux)))
}

func internalError(w http.ResponseWriter, r *http.Request, err error) {
	if service.ClientGone(r, err) {
		return
	}
	attrs := []any{"error", err}
	// The registered pattern names the endpoint without values of the request.
	if route := chi.RouteContext(r.Context()); route != nil {
		attrs = append(attrs, "route", r.Method+" "+route.RoutePattern())
	}
	slog.ErrorContext(r.Context(), "admin request failed", attrs...)
	http.Error(w, "internal server error", http.StatusInternalServerError)
}

func randomToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
