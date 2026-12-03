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
	"strings"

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
			areaHTML[area] = template.HTML(renderArea(area, editables))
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
func renderArea(area string, editables []core.DocumentEditable) string {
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

	var out strings.Builder
	if len(bricks) == 0 {
		out.WriteString(`<p class="patina-empty">Leer — im Studio Bricks hinzufügen.</p>`)
		return out.String()
	}
	for _, brick := range bricks {
		brickType, _ := brick["type"].(string)
		data, _ := brick["data"].(map[string]any)
		fmt.Fprintf(&out, `<div class="patina-brick" data-brick="%s">`, template.HTMLEscapeString(brickType))
		out.WriteString(renderBrick(brickType, data))
		out.WriteString(`</div>`)
	}
	return out.String()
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

// renderBrick renders one brick instance's data as simple HTML.
func renderBrick(brickType string, data map[string]any) string {
	text := func(key string) string {
		value, _ := data[key].(string)
		return template.HTMLEscapeString(value)
	}
	switch brickType {
	case "headline":
		return "<h2>" + text("text") + "</h2>"
	case "richtext":
		return "<div>" + text("text") + "</div>"
	case "image":
		assetID := strings.TrimSpace(text("asset_id"))
		if assetID == "" {
			return `<p class="patina-empty">Kein Bild gewählt.</p>`
		}
		return fmt.Sprintf(`<img src="/admin/api/v1/assets/%s/content" alt="%s" style="max-width:100%%">`,
			template.URLQueryEscaper(assetID), text("caption"))
	case "link":
		return fmt.Sprintf(`<p><a href="%s">%s</a></p>`, text("target"), text("label"))
	case "gallery":
		return `<p class="patina-empty">Galerie (Asset-IDs: ` + text("asset_ids") + `)</p>`
	default:
		return `<p class="patina-empty">Unbekannter Brick-Typ: ` + template.HTMLEscapeString(brickType) + `</p>`
	}
}
