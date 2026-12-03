// Package web holds the public frontend routing: health checks, the SSR
// document delivery and thumbnails (ARCHITECTURE.md §12, §14).
package web

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/patina-cms/patina/internal/core"
	"github.com/patina-cms/patina/internal/render"
	"github.com/patina-cms/patina/internal/service"
)

// SiteRenderer bundles everything the public site needs.
type SiteRenderer struct {
	State     *service.AppState
	Templates *render.TemplateEngine
}

// Router builds the public routes.
func Router(state *service.AppState, templates *render.TemplateEngine) http.Handler {
	renderer := &SiteRenderer{State: state, Templates: templates}
	mux := chi.NewRouter()
	mux.Get("/healthz", healthz)
	mux.Get("/readyz", readiness(state))
	mux.Get("/thumb/{config}/{asset_id}", renderer.thumbnail)
	mux.Get("/*", renderer.document)
	return mux
}

func healthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func readiness(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := state.Pool.Ping(r.Context()); err != nil {
			slog.WarnContext(r.Context(), "readiness check failed", "error", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("not ready"))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
	}
}

// document resolves the path to a published document and renders its
// template with the live editables (ARCHITECTURE.md §12).
func (s *SiteRenderer) document(w http.ResponseWriter, r *http.Request) {
	path := "/" + strings.Trim(chi.URLParam(r, "*"), "/")
	if path == "/" {
		http.NotFound(w, r)
		return
	}
	// Public delivery uses its own read path: published-only, no rights.
	published, live, err := s.loadPublished(r, path)
	if err != nil {
		slog.ErrorContext(r.Context(), "document render failed", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if !published {
		http.NotFound(w, r)
		return
	}

	templateName := live.Template
	if templateName == "" {
		templateName = "site/pages/default.html"
	}
	areas := service.TemplateAreas(templateName)
	areaHTML := make(map[string]any, len(areas))
	for _, area := range areas {
		areaHTML[area] = template.HTML(renderAreaPublic(area, live.Editables))
	}

	page := templateName
	layout := "site/layout.html"
	siteName := s.State.Settings.ValueOf(r.Context(), "site_name")
	data := map[string]any{
		"Document": map[string]any{
			"ID":        live.ID,
			"Path":      live.Path,
			"Title":     live.SeoTitle,
			"NavName":   live.NavName,
			"Language":  live.Language,
			"Published": true,
		},
		"Areas":      areaHTML,
		"SiteName":   siteName,
		"Navigation": s.State.Documents.Navigation(r.Context(), live.Document),
		"Year":       time.Now().Format("2006"),
	}
	html, err := s.Templates.RenderLayout(layout, page, data)
	if err != nil {
		slog.ErrorContext(r.Context(), "document render failed", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(html))
}

// publishedDocument is the loaded document with its live editables.
type publishedDocument struct {
	Document  *core.Document
	ID        int64
	Path      string
	Template  string
	Language  string
	SeoTitle  string
	NavName   string
	Editables []core.DocumentEditable
}

// loadPublished loads a published document and its editables.
func (s *SiteRenderer) loadPublished(r *http.Request, path string) (bool, *publishedDocument, error) {
	// SiteRenderer uses the document service through the state; the
	// public path bypasses rights and only serves published documents.
	document, err := s.State.Documents.GetPublishedByPath(r.Context(), path)
	if err != nil {
		return false, nil, err
	}
	if document == nil {
		return false, nil, nil
	}
	editables, err := s.State.Documents.ListEditablesPublished(r.Context(), document.ID)
	if err != nil {
		return false, nil, err
	}
	return true, &publishedDocument{
		Document:  document,
		ID:        document.ID,
		Path:      document.Path,
		Template:  document.Template,
		Language:  document.Language,
		SeoTitle:  document.SeoTitle,
		NavName:   document.NavName,
		Editables: editables,
	}, nil
}

// thumbnail serves the configured thumbnail of an asset (public cache).
func (s *SiteRenderer) thumbnail(w http.ResponseWriter, r *http.Request) {
	configName := chi.URLParam(r, "config")
	assetID, err := strconv.ParseInt(chi.URLParam(r, "asset_id"), 10, 64)
	if err != nil || assetID < 1 {
		http.NotFound(w, r)
		return
	}
	config, err := s.State.Thumbnails.GetByName(r.Context(), configName)
	if err != nil || config == nil {
		http.NotFound(w, r)
		return
	}
	// Public thumbnails only render images of image type; the full
	// content stays behind the session.
	mimeType, reader, renderErr := s.State.Assets.ThumbnailPublic(r.Context(), assetID, *config)
	if renderErr != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = reader.Close() }()
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, reader)
}

// renderAreaPublic renders one editable area's brick list to public HTML.
func renderAreaPublic(area string, editables []core.DocumentEditable) string {
	var bricks []map[string]any
	for _, editable := range editables {
		if editable.Name != "areas:"+area {
			continue
		}
		var content struct {
			Bricks []map[string]any `json:"bricks"`
		}
		if err := json.Unmarshal(editable.Data, &content); err != nil {
			continue
		}
		bricks = content.Bricks
		break
	}
	var out strings.Builder
	for _, brick := range bricks {
		brickType, _ := brick["type"].(string)
		data, _ := brick["data"].(map[string]any)
		out.WriteString(renderBrickPublic(brickType, data))
	}
	return out.String()
}

// renderBrickPublic renders one brick for the public site (no markers).
func renderBrickPublic(brickType string, data map[string]any) string {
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
			return ""
		}
		return fmt.Sprintf(`<img src="/thumb/thumb/%s" alt="%s" style="max-width:100%%">`,
			template.URLQueryEscaper(assetID), text("caption"))
	case "link":
		return fmt.Sprintf(`<p><a href="%s">%s</a></p>`, text("target"), text("label"))
	case "gallery":
		return ""
	default:
		return ""
	}
}
