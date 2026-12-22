package admin

// Theme template listing for the editor-style template selection:
// GET /admin/api/v1/document-templates returns the page templates the
// active theme provides (site/documents/*.html). With ?site_id=<id> the
// listing comes from that site's theme (site override over default).

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// templateListingEngine resolves the engine for a template listing:
// the site's theme when ?site_id= names a site, else the default.
func templateListingEngine(r *http.Request, state *service.AppState, themes *render.ThemeResolver) (*render.TemplateEngine, error) {
	raw := r.URL.Query().Get("site_id")
	if raw == "" {
		return themes.Default()
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		return themes.Default()
	}
	key, err := state.Documents.SiteKey(r.Context(), id)
	if err != nil {
		return nil, err
	}
	return themes.Engine(key)
}

// apiListDocumentTemplates lists the selectable page templates.
func apiListDocumentTemplates(state *service.AppState, themes *render.ThemeResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		templates, err := templateListingEngine(r, state, themes)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, templates.DocumentTemplates())
	}
}

// apiListControllers lists the registered template controllers
// applicable to a template + site (document settings selection).
func apiListControllers(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		siteKey := ""
		if raw := r.URL.Query().Get("site_id"); raw != "" {
			if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
				key, err := state.Documents.SiteKey(r.Context(), id)
				if err != nil {
					respondError(w, r, err)
					return
				}
				siteKey = key
			}
		}
		writeJSON(w, http.StatusOK, state.DocumentControllers.ControllersFor(siteKey, r.URL.Query().Get("template")))
	}
}

// registerTemplateRoutes adds the template listing endpoint.
func registerTemplateRoutes(api chi.Router, state *service.AppState, themes *render.ThemeResolver) {
	api.Get("/document-templates", apiListDocumentTemplates(state, themes))
	api.Get("/controllers", apiListControllers(state))
	api.Get("/email-templates", func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		templates, err := templateListingEngine(r, state, themes)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, templates.EmailTemplates())
	})
}
