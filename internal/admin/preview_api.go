package admin

// Preview endpoint: renders a document with its live editables into the
// page template so the studio can show the layout (ARCHITECTURE.md
// §5.7 rule 8 — read-only, noindex, session + can_view). The editmode
// view places markers the studio editor attaches inputs to.

import (
	"net/http"

	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/service"
)

func apiDocumentPreview(state *service.AppState, templates *render.TemplateEngine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		document, err := state.Documents.Get(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if document == nil {
			writeAPIError(w, http.StatusNotFound, "not_found", "Nicht gefunden.", nil)
			return
		}
		editables, err := state.Documents.Editables(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		// Editors see the working draft on top of the live state.
		draft, err := state.Documents.ListEditablesDraft(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if len(draft) > 0 {
			editables = draft
		}

		templateName := document.Template
		if templateName == "" {
			templateName = "site/pages/default.html"
		}
		layoutName := "site/layout.html"

		data := map[string]any{
			"Document": map[string]any{
				"ID":        document.ID,
				"Path":      document.Path,
				"Title":     document.SeoTitle,
				"NavName":   document.NavName,
				"Published": document.Published,
			},
			// ReferenceCMS-style placements: {{ .Doc.Input "headline" }},
			// {{ .Doc.Area "content" }} with editmode markers.
			"Doc": render.NewDocumentView(r.Context(), editables, state.Bricks, state.Editables, previewAssetURL, true, state.Objects),
			// Nested navigation so the preview shows the real page
			// chrome (Unter-Seiten included).
			"Navigation": state.Documents.Navigation(r.Context(), document),
		}

		html, err := templates.RenderLayout(layoutName, templateName, data)
		if err != nil {
			respondError(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Robots-Tag", "noindex")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(html))
	}
}

// previewAssetURL serves the full-quality asset behind the session.
func previewAssetURL(assetID, _ string) string {
	return "/admin/api/v1/assets/" + assetID + "/content"
}
