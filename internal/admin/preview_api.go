package admin

// Preview endpoint: renders a document with its live editables into the
// page template so the studio can show the layout with the editable
// areas (ARCHITECTURE.md §5.7 rule 8 — read-only, noindex, session +
// can_view).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"

	"github.com/patina-cms/patina/internal/core"
	"github.com/patina-cms/patina/internal/render"
	"github.com/patina-cms/patina/internal/service"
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

		areas := service.TemplateAreas(templateName)
		areaHTML := make(map[string]any, len(areas))
		for _, area := range areas {
			areaHTML[area] = template.HTML(renderArea(state, area, editables, true))
		}

		data := map[string]any{
			"Document": map[string]any{
				"ID":        document.ID,
				"Path":      document.Path,
				"Title":     document.SeoTitle,
				"NavName":   document.NavName,
				"Published": document.Published,
			},
			"Areas": areaHTML,
			// Flat editables placed by the template:
			// {{ index .Editables "headline" }}.
			"Editables": editableView(state, editables, true),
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

// renderArea renders one editable area's brick list to HTML with visible
// markers per brick.
func renderArea(state *service.AppState, area string, editables []core.DocumentEditable, editmode bool) string {
	var bricks []map[string]any
	for _, editable := range editables {
		if editable.Name != "areas:"+area {
			continue
		}
		var content struct {
			Bricks []map[string]any `json:"bricks"`
		}
		if err := json.Unmarshal(normalizeEditableJSON(editable.Data), &content); err != nil {
			continue
		}
		bricks = content.Bricks
		break
	}

	var out bytes.Buffer
	if len(bricks) == 0 {
		out.WriteString(`<p class="patina-empty">Leer — im Studio Bricks hinzufügen.</p>`)
		return out.String()
	}
	for _, brick := range bricks {
		brickType, _ := brick["type"].(string)
		data, _ := brick["data"].(map[string]any)
		if editmode {
			fmt.Fprintf(&out, `<div class="patina-brick" data-brick="%s" data-brick-type="%s">`,
				template.HTMLEscapeString(brickType), template.HTMLEscapeString(brickType))
		} else {
			fmt.Fprintf(&out, `<div class="patina-brick" data-brick="%s">`, template.HTMLEscapeString(brickType))
		}
		out.WriteString(state.Bricks.Render(brickType, data, previewAssetURL))
		out.WriteString(`</div>`)
	}
	return out.String()
}

// previewAssetURL serves the full-quality asset behind the session.
func previewAssetURL(assetID string) string {
	return "/admin/api/v1/assets/" + template.URLQueryEscaper(assetID) + "/content"
}

// editableView renders the flat (non-area) editables for template
// placement: {{ index .Editables "headline" }}. In editmode each value
// carries a marker so the studio can attach inputs.
func editableView(state *service.AppState, editables []core.DocumentEditable, editmode bool) map[string]template.HTML {
	view := map[string]template.HTML{}
	for _, editable := range editables {
		if editable.Name == "" || isAreaEditable(editable.Name) {
			continue
		}
		var data map[string]any
		if err := json.Unmarshal(normalizeEditableJSON(editable.Data), &data); err != nil {
			continue
		}
		rendered := state.Editables.Render(editable.Type, data, previewAssetURL)
		if editmode {
			rendered = fmt.Sprintf(`<span data-patina-editable="%s" data-patina-type="%s">%s</span>`,
				template.JSEscapeString(editable.Name), template.HTMLEscapeString(editable.Type), rendered)
		}
		view[editable.Name] = template.HTML(rendered)
	}
	return view
}

func isAreaEditable(name string) bool {
	return len(name) > 6 && name[:6] == "areas:"
}

// normalizeEditableJSON unwraps a doubly-encoded JSON string (rows
// stored by older versions) before decoding.
func normalizeEditableJSON(data json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 1 && trimmed[0] == '"' {
		var inner string
		if err := json.Unmarshal(trimmed, &inner); err == nil && json.Valid([]byte(inner)) {
			return json.RawMessage(inner)
		}
	}
	return data
}
