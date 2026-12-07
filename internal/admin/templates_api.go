package admin

// Theme template listing for the editor-style template selection:
// GET /admin/api/v1/document-templates returns the page templates the
// active theme provides (site/pages/*.html).

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/service"
)

// apiListDocumentTemplates lists the selectable page templates.
func apiListDocumentTemplates(state *service.AppState, templates *render.TemplateEngine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		writeJSON(w, http.StatusOK, templates.PageTemplates())
	}
}

// registerTemplateRoutes adds the template listing endpoint.
func registerTemplateRoutes(api chi.Router, state *service.AppState, templates *render.TemplateEngine) {
	api.Get("/document-templates", apiListDocumentTemplates(state, templates))
	api.Get("/email-templates", func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		writeJSON(w, http.StatusOK, templates.EmailTemplates())
	})
}
