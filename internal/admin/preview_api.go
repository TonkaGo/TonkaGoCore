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
	"github.com/tonkago/tonkago/internal/core/htmlsan"
	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/site"
)

func apiDocumentPreview(state *service.AppState, templates *render.TemplateEngine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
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
		// The user's own autosave draft wins over the shared working
		// draft (rule 3, §5.7).
		ownDraft, own, err := state.Documents.AutoSaveDraftEditables(r.Context(), access, userID, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if ownDraft != nil && len(own) > 0 {
			editables = overlayDraftEditables(editables, own)
		}

		templateName := document.Template
		if templateName == "" {
			templateName = "site/pages/default.html"
		}
		layoutName := "site/layout.html"

		view := previewDocumentView(r.Context(), state, access, document.Language, editables)
		data := map[string]any{
			"Document": map[string]any{
				"ID":        document.ID,
				"Path":      document.Path,
				"Title":     document.SeoTitle,
				"NavName":   document.NavName,
				"Published": document.Published,
			},
			// editor-style placements: {{ .Doc.Editable.Input "headline" }},
			// {{ .Doc.Editable.Area "content" }} with editmode markers.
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
				Objects: service.NewPageObjectReader(state.Objects, document.Language),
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
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		// Draft content must not land in shared caches.
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(html))
	}
}

// apiDocumentVersionPreview renders one snapshot version read-only
// (can_view), like the editor preview but with the version's
// sanitized editables and live=false. A missing or malformed
// snapshot answers with an error instead of falling back to the
// current document state (the ReferenceCMS version preview must never
// silently show the wrong content).
func apiDocumentVersionPreview(state *service.AppState, templates *render.TemplateEngine) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		number, ok := apiVersionNumber(w, r)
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
		_, editables, err := state.Documents.VersionEditables(r.Context(), access, id, number)
		if err != nil {
			respondError(w, r, err)
			return
		}
		templateName := document.Template
		if templateName == "" {
			templateName = "site/pages/default.html"
		}
		layoutName := "site/layout.html"
		view := previewDocumentView(r.Context(), state, access, document.Language, editables)
		data := map[string]any{
			"Document": map[string]any{
				"ID":        document.ID,
				"Path":      document.Path,
				"Title":     document.SeoTitle,
				"NavName":   document.NavName,
				"Published": false,
			},
			"Doc":        view,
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
				Objects: service.NewPageObjectReader(state.Objects, document.Language),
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
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(html))
	}
}

func previewDocumentView(ctx context.Context, state *service.AppState, access core.UserAccess, language string, rows []core.DocumentEditable) *render.DocumentView {
	view := render.NewDocumentView(ctx, rows, state.Bricks, state.Editables, previewAssetURL, true, state.Objects)
	view.SetLanguageSupport(languageSupportForPreview(ctx, state, language))
	view.SetTranslationRecorder(state.Settings.RecordTranslation)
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
	view.SetAssetFolderAssets(func(ctx context.Context, id int64, recursive bool, kind string) ([]core.Asset, error) {
		if state.Assets == nil {
			return nil, fmt.Errorf("asset service unavailable")
		}
		return state.Assets.FolderAssets(ctx, access, id, recursive, kind)
	})
	return view
}

func apiBrickPreview(state *service.AppState) http.HandlerFunc {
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
		var request struct {
			Type string         `json:"type"`
			Data map[string]any `json:"data"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "invalid", "Ungültige Blockvorschau.", nil)
			return
		}
		// The preview renders client data outside the save pipeline;
		// wysiwyg-shaped values ({ "text": "<html>" }) go through the
		// shared allowlist sanitizer first.
		if sanitized, ok := sanitizePreviewData(request.Data).(map[string]any); ok {
			request.Data = sanitized
		}
		kind := request.Type
		if state.Bricks == nil {
			writeAPIError(w, http.StatusServiceUnavailable, "unavailable", "Bricks sind nicht verfügbar.", nil)
			return
		}
		if _, ok := state.Bricks.Type(kind); !ok {
			writeAPIError(w, http.StatusNotFound, "not_found", "Brick-Typ nicht gefunden.", nil)
			return
		}
		view := previewDocumentView(r.Context(), state, access, document.Language, nil)
		result, err := view.Editable().Brick(kind, request.Data)
		if err != nil {
			respondError(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Robots-Tag", "noindex")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		writeJSON(w, http.StatusOK, map[string]string{"html": string(result)})
	}
}

// sanitizePreviewData walks preview payloads and sanitizes wysiwyg
// shaped values ({ "text": "<html>" }) with the shared allowlist.
func sanitizePreviewData(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		if text, ok := typed["text"].(string); ok {
			typed["text"] = htmlsan.Sanitize(text)
		}
		for key, item := range typed {
			typed[key] = sanitizePreviewData(item)
		}
		return typed
	case []any:
		for index, item := range typed {
			typed[index] = sanitizePreviewData(item)
		}
		return typed
	default:
		return value
	}
}

// previewAssetURL uses the protected thumbnail endpoint for named presets.
func previewAssetURL(assetID, thumbnail string) string {
	if thumbnail != "" {
		return "/admin/api/v1/assets/" + assetID + "/thumb/" + url.PathEscape(thumbnail)
	}
	return "/admin/api/v1/assets/" + assetID + "/content"
}

// overlayDraftEditables replaces editable data by name with the draft's
// values, keeping the types of existing rows and appending draft-only
// rows (the own autosave draft over the working chain).
func overlayDraftEditables(rows []core.DocumentEditable, draft []core.DocumentEditable) []core.DocumentEditable {
	merged := make([]core.DocumentEditable, len(rows), len(rows)+len(draft))
	copy(merged, rows)
	index := make(map[string]int, len(merged)+len(draft))
	for i, row := range merged {
		index[row.Name] = i
	}
	for _, row := range draft {
		if i, ok := index[row.Name]; ok {
			merged[i].Data = row.Data
			continue
		}
		index[row.Name] = len(merged)
		merged = append(merged, row)
	}
	return merged
}
