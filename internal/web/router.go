// Package web holds the public frontend routing: health checks, the SSR
// document delivery and thumbnails (ARCHITECTURE.md §12, §14).
package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/search"
	"github.com/tonkago/tonkago/internal/service"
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
	mux.Get("/search", renderer.publicSearch)
	mux.Get("/sitemap.xml", renderer.sitemap)
	mux.Get("/thumb/{config}/{asset_id}", renderer.thumbnail)
	mux.Get("/asset/{asset_id}", renderer.assetDownload)
	mux.Get("/*", renderer.document)
	return mux
}

func healthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

// publicSearch serves the site search (published elements only, JSON);
// it requires a configured search backend.
func (s *SiteRenderer) publicSearch(w http.ResponseWriter, r *http.Request) {
	if s.State.Search == nil || !s.State.Search.Enabled() {
		http.Error(w, "search not configured", http.StatusServiceUnavailable)
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset := (page - 1) * limit
	result, err := s.State.Search.Search(r.Context(), search.Query{
		Term:          r.URL.Query().Get("q"),
		Kinds:         search.KindsFromParam(r.URL.Query().Get("kinds")),
		PublishedOnly: true,
		Limit:         limit,
		Offset:        offset,
	})
	if err != nil {
		slog.ErrorContext(r.Context(), "public search failed", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=30")
	w.WriteHeader(http.StatusOK)
	encoder := json.NewEncoder(w)
	_ = encoder.Encode(result)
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
// template with the live editables (ARCHITECTURE.md §12). Successful
// page renders are cached in the shared cache (tag "ssr") and served
// from there; every document event invalidates the tag.
func (s *SiteRenderer) document(w http.ResponseWriter, r *http.Request) {
	requestPath := "/" + strings.Trim(chi.URLParam(r, "*"), "/")
	site := s.resolveSite(r)
	// Redirects (ReferenceCMS style): exact source match before the document
	// resolution, site-scoped entries win over global ones.
	if s.State.Redirects != nil {
		var siteID *int64
		if site != nil {
			siteID = &site.ID
		}
		if redirect, err := s.State.Redirects.Find(r.Context(), siteID, requestPath); err == nil && redirect != nil {
			status := int(redirect.StatusCode)
			if status != 301 && status != 302 {
				status = 301
			}
			http.Redirect(w, r, redirect.Target, status)
			return
		}
	}
	// Multi-site: on a site domain the path resolves below the site
	// root (Startseite); the direct path lookup stays the fallback.
	path := requestPath
	if site != nil && site.RootDocumentID != nil {
		rootPath, err := s.State.Documents.DocumentPath(r.Context(), *site.RootDocumentID)
		if err == nil {
			path = strings.TrimSuffix(rootPath, "/") + requestPath
		}
	}
	if requestPath == "/" && (site == nil || site.RootDocumentID == nil) {
		http.NotFound(w, r)
		return
	}
	// Output cache (only for known sites or the local default host, and
	// only for parameter-less GETs so attacker-controlled hosts cannot
	// fill the cache and query variants do not collide).
	cacheKey := s.ssrCacheKey(r, site, requestPath)
	if cacheKey != "" {
		if html, ok, err := s.State.Cache.Get(r.Context(), cacheKey); err == nil && ok {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "public, max-age=60")
			w.Header().Set("X-Tonkago-Cache", "hit")
			_, _ = w.Write([]byte(html))
			return
		}
	}
	// Public delivery uses its own read path: published-only, no rights.
	found, live, err := s.loadPublished(r, path)
	if err != nil {
		slog.ErrorContext(r.Context(), "document render failed", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if !found {
		// Site 404 page (ReferenceCMS-style error document).
		if site != nil && site.ErrorDocumentID != nil {
			errorDoc, errorEditables, err := s.State.Documents.PublishedDocumentWithEditables(r.Context(), *site.ErrorDocumentID)
			if err == nil {
				errorHTML, renderErr := s.renderDocumentHTML(r, errorDoc, errorEditables, site)
				if renderErr == nil {
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					w.WriteHeader(http.StatusNotFound)
					_, _ = w.Write([]byte(errorHTML))
					return
				}
			}
		}
		http.NotFound(w, r)
		return
	}
	// Link documents redirect to their resolved target (internal IDs
	// resolve at request time, so moves and renames keep working).
	if live.Document.Type == core.DocumentTypeLink {
		target := s.State.Documents.LinkTargetOf(r.Context(), live.Document)
		if target != "" && target != requestPath {
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		http.NotFound(w, r)
		return
	}
	// Email documents are studio-managed mails, not public pages.
	if live.Document.Type == core.DocumentTypeEmail {
		http.NotFound(w, r)
		return
	}
	html, renderErr := s.renderDocumentHTML(r, live.Document, live.Editables, site)
	if renderErr != nil {
		// Missing theme template (the core ships no templates): 404.
		if errors.Is(renderErr, render.ErrTemplateMissing) {
			slog.Warn("document template missing", "path", live.Document.Path, "template", live.Document.Template)
			http.NotFound(w, r)
			return
		}
		slog.ErrorContext(r.Context(), "document render failed", "error", renderErr)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if cacheKey != "" {
		_ = s.State.Cache.Set(r.Context(), cacheKey, html, time.Duration(s.ssrTTL())*time.Second, "ssr")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(html))
}

// ssrCacheKey builds the output cache key; empty when caching does not
// apply (no cache configured, query parameters, unknown host).
func (s *SiteRenderer) ssrCacheKey(r *http.Request, site *core.Site, requestPath string) string {
	if s.State.Cache == nil || s.ssrTTL() <= 0 || r.URL.RawQuery != "" || r.Method != http.MethodGet {
		return ""
	}
	host := strings.ToLower(strings.SplitN(r.Host, ":", 2)[0])
	// Only cache known sites and the local default host: arbitrary Host
	// headers must not be able to fill the cache.
	if site == nil && host != "localhost" && host != "127.0.0.1" {
		return ""
	}
	return "ssr:" + host + ":" + requestPath
}

// ssrTTL returns the configured output cache TTL in seconds.
func (s *SiteRenderer) ssrTTL() int {
	return s.State.Config.SSRCacheTTL
}

// assetDownload serves the content of an asset for public link
// documents (ReferenceCMS-style asset links); publishing a link to an asset
// is the explicit act that makes it public.
func (s *SiteRenderer) assetDownload(w http.ResponseWriter, r *http.Request) {
	assetID, err := strconv.ParseInt(chi.URLParam(r, "asset_id"), 10, 64)
	if err != nil || assetID < 1 {
		http.NotFound(w, r)
		return
	}
	asset, reader, err := s.State.Assets.OpenContentPublic(r.Context(), assetID)
	if err != nil || reader == nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = reader.Close() }()
	if asset.MimeType != "" {
		w.Header().Set("Content-Type", asset.MimeType)
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("ETag", `"`+asset.Checksum+`"`)
	w.Header().Set("Cache-Control", "public, max-age=3600")

	// Media streams (video/audio) answer Range requests so players can
	// seek; everything else streams in one piece.
	if seeker, ok := reader.(io.ReadSeeker); ok && isMediaMime(asset.MimeType) && r.Header.Get("Range") != "" {
		http.ServeContent(w, r, filepathBaseName(asset.Path), time.Time{}, seeker)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, reader)
}

// isMediaMime reports media types that benefit from Range streaming.
func isMediaMime(mimeType string) bool {
	family := strings.SplitN(mimeType, "/", 2)[0]
	return family == "video" || family == "audio"
}

// filepathBaseName is the last path segment.
func filepathBaseName(path string) string {
	for index := len(path) - 1; index >= 0; index-- {
		if path[index] == '/' {
			return path[index+1:]
		}
	}
	return path
}

// resolveSite matches the request host against the site domains.
func (s *SiteRenderer) resolveSite(r *http.Request) *core.Site {
	host := strings.SplitN(r.Host, ":", 2)[0]
	if host == "" || host == "localhost" || host == "127.0.0.1" {
		return nil
	}
	site, err := s.State.Documents.FindSiteByHost(r.Context(), host)
	if err != nil || site == nil {
		return nil
	}
	return site
}

// renderDocumentHTML renders one published document into HTML (the
// caller writes it and may cache the result).
func (s *SiteRenderer) renderDocumentHTML(r *http.Request, document *core.Document, editables []core.DocumentEditable, site *core.Site) (string, error) {
	templateName := document.Template
	if templateName == "" {
		templateName = "site/pages/default.html"
	}

	page := templateName
	layout := "site/layout.html"
	siteName := s.State.Settings.ValueOf(r.Context(), "site_name")
	if site != nil && site.Name != "" {
		siteName = site.Name
	}
	data := map[string]any{
		"Document": map[string]any{
			"ID":        document.ID,
			"Path":      document.Path,
			"Title":     document.SeoTitle,
			"NavName":   document.NavName,
			"Language":  document.Language,
			"Published": true,
		},
		// One-pass SSR: every area, brick and editable placement is
		// baked into this single HTML response.
		"Doc":        render.NewDocumentView(r.Context(), editables, s.State.Bricks, s.State.Editables, publicAssetURL, false, s.State.Objects),
		"SiteName":   siteName,
		"Navigation": s.State.Documents.Navigation(r.Context(), document),
		"Year":       time.Now().Format("2006"),
	}
	html, err := s.Templates.RenderLayout(layout, page, data)
	if err != nil {
		return "", fmt.Errorf("render layout %s: %w", page, err)
	}
	return html, nil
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

// publicAssetURL serves the cached thumbnail for the public site; the
// named thumbnail config is respected when the template asks for one.
func publicAssetURL(assetID, thumbnail string) string {
	if thumbnail == "" {
		thumbnail = "thumb"
	}
	return "/thumb/" + thumbnail + "/" + assetID
}
