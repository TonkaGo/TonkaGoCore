package admin

// Preview endpoint: renders a document with its live editables into the
// page template so the studio can show the layout (ARCHITECTURE.md
// §5.7 rule 8 — read-only, noindex, session + can_view). The editmode
// view places markers the studio editor attaches inputs to.

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/site"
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

		view := render.NewDocumentView(r.Context(), editables, state.Bricks, state.Editables, previewAssetURL, true, state.Objects)
		view.SetLanguageSupport(languageSupportForPreview(r.Context(), state, document.Language))
		view.SetAssetLookup(func(ctx context.Context, id int64) (*core.Asset, error) {
			if state.Assets == nil {
				return nil, fmt.Errorf("asset service unavailable")
			}
			return state.Assets.Get(ctx, access, id)
		})
		view.SetAssetFolderImages(func(ctx context.Context, id int64) ([]int64, error) {
			if state.Assets == nil {
				return nil, fmt.Errorf("asset service unavailable")
			}
			return state.Assets.FolderImages(ctx, access, id)
		})
		data := map[string]any{
			"Document": map[string]any{
				"ID":        document.ID,
				"Path":      document.Path,
				"Title":     document.SeoTitle,
				"NavName":   document.NavName,
				"Published": document.Published,
			},
			// editor-style placements: {{ .Doc.Input "headline" }},
			// {{ .Doc.Area "content" }} with editmode markers.
			"Doc": view,
			// Nested navigation so the preview shows the real page
			// chrome (Unter-Seiten included).
			"Navigation": state.Documents.Navigation(r.Context(), document),
			"Subject":    document.EmailSubject,
			"Data":       map[string]any{},
			"Form": map[string]any{"Token": "", "Preview": true,
				"Values": url.Values{}, "Errors": map[string]string{}},
			"SiteName": state.Settings.ValueOf(r.Context(), "site_name"),
		}
		if document.Type == core.DocumentTypePage {
			controllerData, controllerErr := state.PageControllers.Execute(r.Context(), templateName, site.PageRequest{
				DocumentID: document.ID, Path: document.Path, Language: document.Language, Preview: true,
				Objects: service.NewPageObjectReader(state.Objects),
			})
			if controllerErr != nil {
				respondError(w, r, controllerErr)
				return
			}
			data["Controller"] = controllerData
		}

		var html string
		if document.Type == core.DocumentTypeEmail && strings.HasPrefix(templateName, "site/emails/") {
			html, err = templates.Render(templateName, data)
		} else {
			html, err = templates.RenderLayout(layoutName, templateName, data)
		}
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

// previewAssetURL uses the protected thumbnail endpoint for named presets.
func previewAssetURL(assetID, thumbnail string) string {
	if thumbnail != "" {
		return "/admin/api/v1/assets/" + assetID + "/thumb/" + url.PathEscape(thumbnail)
	}
	return "/admin/api/v1/assets/" + assetID + "/content"
}
