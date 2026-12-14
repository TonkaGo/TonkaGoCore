package admin

// Redirects API: CRUD under /redirects (editor style route aliases).
// Reads need any authenticated user, writes settings.manage.

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store"
)

// redirectMap serializes a redirect with snake_case API fields.
func redirectMap(redirect *store.Redirect) map[string]any {
	return map[string]any{
		"id":          redirect.ID,
		"site_id":     redirect.SiteID,
		"source":      redirect.Source,
		"target":      redirect.Target,
		"status_code": redirect.StatusCode,
		"created_at":  redirect.CreatedAt.Time.Format(time.RFC3339),
		"updated_at":  redirect.UpdatedAt.Time.Format(time.RFC3339),
	}
}

// apiListRedirects returns every redirect ordered by source.
func apiListRedirects(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		redirects, err := state.Redirects.List(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(redirects))
		for index := range redirects {
			rows = append(rows, redirectMap(&redirects[index]))
		}
		writeJSON(w, http.StatusOK, map[string]any{"redirects": rows})
	}
}

// redirectBody is the shared create/update payload.
type redirectBody struct {
	SiteID     *int64 `json:"site_id"`
	Source     string `json:"source"`
	Target     string `json:"target"`
	StatusCode int    `json:"status_code"`
}

// isLocalRedirectTarget reports whether a redirect target stays on
// this site: an absolute local path only — no scheme, no host, no
// protocol-relative "//", no backslash/control trickery. Anything
// else would turn the public redirect into an open redirect.
func isLocalRedirectTarget(target string) bool {
	if target == "" || target[0] != '/' || strings.HasPrefix(target, "//") {
		return false
	}
	if strings.ContainsAny(target, "\\\r\n") {
		return false
	}
	parsed, err := url.Parse(target)
	return err == nil && parsed.Scheme == "" && parsed.Host == ""
}

// validRedirectBody validates source/target/status; answers with a
// writeAPIError and false when invalid.
func validRedirectBody(w http.ResponseWriter, body redirectBody, requireSite bool) bool {
	if body.Source == "" || body.Target == "" {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "source und target sind erforderlich.", nil)
		return false
	}
	if !isLocalRedirectTarget(body.Target) {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "target muss ein lokaler Pfad sein (beginnend mit /).", nil)
		return false
	}
	if requireSite || body.Source[0] != '/' {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "source muss mit / beginnen.", nil)
		return false
	}
	if body.StatusCode == 0 {
		body.StatusCode = 301
	}
	if body.StatusCode != 301 && body.StatusCode != 302 {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "status_code muss 301 oder 302 sein.", nil)
		return false
	}
	return true
}

// apiCreateRedirect validates and stores a new redirect.
func apiCreateRedirect(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, http.StatusForbidden, "forbidden", "Keine Berechtigung.", nil)
			return
		}
		var body redirectBody
		if err := decodeJSON(r, &body); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		if !validRedirectBody(w, body, false) {
			return
		}
		created, err := state.Redirects.Create(r.Context(), body.SiteID, body.Source, body.Target, body.StatusCode)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, redirectMap(created))
	}
}

// apiUpdateRedirect changes source/target/status.
func apiUpdateRedirect(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, http.StatusForbidden, "forbidden", "Keine Berechtigung.", nil)
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var body redirectBody
		if err := decodeJSON(r, &body); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		if !validRedirectBody(w, body, false) {
			return
		}
		updated, err := state.Redirects.Update(r.Context(), id, body.Source, body.Target, body.StatusCode)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, redirectMap(updated))
	}
}

// apiDeleteRedirect removes a redirect; unknown IDs stay 204.
func apiDeleteRedirect(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, http.StatusForbidden, "forbidden", "Keine Berechtigung.", nil)
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		if err := state.Redirects.Delete(r.Context(), id); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// registerRedirectRoutes adds the redirect endpoints to the API router.
func registerRedirectRoutes(api chi.Router, state *service.AppState) {
	api.Get("/redirects", apiListRedirects(state))
	api.Post("/redirects", apiWithCSRF(state, apiCreateRedirect(state)))
	api.Put("/redirects/{id}", apiWithCSRF(state, apiUpdateRedirect(state)))
	api.Delete("/redirects/{id}", apiWithCSRF(state, apiDeleteRedirect(state)))
}
