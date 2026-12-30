// Package web holds the public frontend routing: health checks, the SSR
// document delivery and thumbnails (ARCHITECTURE.md §12, §14).
package web

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/TonkaGo/TonkaGoCore/internal/formview"
	siteform "github.com/TonkaGo/TonkaGoCore/site/form"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/httpsec"
	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	editabletypes "github.com/TonkaGo/TonkaGoCore/internal/editables"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/search"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	controllersite "github.com/TonkaGo/TonkaGoCore/site"
)

// SiteRenderer bundles everything the public site needs.
type SiteRenderer struct {
	catalogs languageCache
	State    *service.AppState
	Themes   *render.ThemeResolver
}

// Router builds the public routes.
func Router(state *service.AppState, themes *render.ThemeResolver) http.Handler {
	renderer := &SiteRenderer{State: state, Themes: themes}
	mux := chi.NewRouter()
	mux.Get("/healthz", healthz)
	mux.Get("/readyz", readiness(state))
	mux.Get("/search", renderer.whenOpen(renderer.publicSearch))
	mux.Get("/sitemap.xml", renderer.whenOpen(renderer.sitemap))
	mux.Get("/robots.txt", renderer.robots)
	mux.Get("/thumb/{config}/{asset_id}", renderer.thumbnail)
	mux.Get("/video-thumb/{config}/{asset_id}", renderer.videoThumbnail)
	mux.Get("/asset/{asset_id}", renderer.assetDownload)
	mux.Get("/static/*", renderer.staticFiles)
	mux.Get("/brick-assets/{brick_type}/{file}", renderer.brickAsset)
	mux.Get(render.ThemeAssetPrefix+"{file}", renderer.themeAsset)
	mux.Get(siteform.AssetBase+".js", formAsset("assets/forms.js", "text/javascript; charset=utf-8"))
	mux.Get(siteform.AssetBase+".css", formAsset("assets/forms.css", "text/css; charset=utf-8"))
	mux.Get("/*", renderer.whenOpen(renderer.notFoundEvent(renderer.document)))
	mux.Head("/*", renderer.whenOpen(renderer.document))
	mux.Post("/*", renderer.whenOpen(renderer.document))
	// Baseline headers for every public response; a handler that sets its
	// own value keeps it.
	return httpsec.Headers("SAMEORIGIN")(withSiteEvents(state, mux))
}

// withSiteEvents puts the event bus emitter on the request context
// (site.Context.Emit, form events).
func withSiteEvents(state *service.AppState, next http.Handler) http.Handler {
	if state.SiteEvents == nil {
		return next
	}
	emit := controllersite.EventEmitter(state.SiteEvents)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(controllersite.WithEventEmitter(r.Context(), emit)))
	})
}

// statusRecorder remembers the status code of a response.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(body []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(body)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// notFoundEvent emits page.not_found for page requests answered with
// 404 (rate limited on the bus; path only, no query or visitor data).
func (s *SiteRenderer) notFoundEvent(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		recorder := &statusRecorder{ResponseWriter: w}
		next(recorder, r)
		if recorder.status == http.StatusNotFound {
			path := r.URL.Path
			if len(path) > 300 {
				path = path[:300]
			}
			controllersite.EmitHostEvent(r.Context(), "page.not_found", map[string]any{"path": strings.ToValidUTF8(path, ""), "host": strings.ToLower(r.Host)})
		}
	}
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
	kinds := make([]string, 0)
	for _, kind := range search.KindsFromParam(r.URL.Query().Get("kinds")) {
		// Only documents are enumerated publicly. Assets are
		// indexed published:true unconditionally, so the
		// published filter cannot gate them (their bytes stay
		// reference-gated). Objects are likewise not enumerated:
		// an anonymous kinds=object query would list the keys and
		// paths of every published object, including ones no
		// template exposes. Site templates surface the objects
		// they choose; the search exposes pages.
		if string(kind) == string(search.KindDocument) {
			kinds = append(kinds, kind)
		}
	}
	if len(kinds) == 0 {
		// Nothing public was requested (dropped kinds above): an
		// empty kind list here would otherwise mean "all kinds"
		// in the engine filter.
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=30")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(search.Result{Hits: []search.Hit{}, Limit: limit, Offset: offset})
		return
	}
	result, err := s.searchPages(r, search.Query{
		Term:          r.URL.Query().Get("q"),
		Kinds:         kinds,
		PublishedOnly: true,
		Limit:         limit,
		Offset:        offset,
	})
	if err != nil {
		slog.ErrorContext(r.Context(), "public search failed", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if term := strings.TrimSpace(r.URL.Query().Get("q")); term != "" && result.Total == 0 && offset <= 0 {
		if runes := []rune(term); len(runes) > 100 {
			term = string(runes[:100])
		}
		controllersite.EmitHostEvent(r.Context(), "search.no_results", map[string]any{"query": strings.ToValidUTF8(term, "")})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=30")
	w.WriteHeader(http.StatusOK)
	encoder := json.NewEncoder(w)
	_ = encoder.Encode(result)
}

// searchPages answers a visitor's search with the pages of the requested
// website. The index holds every document of the installation, so the hits
// are filtered before paging: neither hits nor total show emails, snippets
// or pages of other websites.
func (s *SiteRenderer) searchPages(r *http.Request, query search.Query) (search.Result, error) {
	const batch, maxScanned = 100, 1000
	ctx, start := r.Context(), time.Now()
	site, err := s.resolveSite(r)
	if err == nil && site == nil {
		site, err = s.State.Documents.DefaultSite(ctx)
	}
	if err != nil {
		return search.Result{}, err
	}
	ownerOf, err := s.State.Documents.SiteOwner(ctx, site)
	if err != nil {
		return search.Result{}, err
	}
	if query.Limit <= 0 || query.Limit > batch {
		query.Limit = 25
	}
	offset, limit := max(query.Offset, 0), query.Limit
	result := search.Result{Hits: []search.Hit{}, Limit: limit, Offset: offset}
	for scanned := 0; scanned < maxScanned; scanned += batch {
		query.Limit, query.Offset = batch, scanned
		raw, err := s.State.Search.Search(ctx, query)
		if err != nil {
			return search.Result{}, err
		}
		ids := make([]int64, 0, len(raw.Hits))
		for _, hit := range raw.Hits {
			ids = append(ids, hit.ID)
		}
		pages, err := s.State.QuickSearch.PublicPages(ctx, ids)
		if err != nil {
			return search.Result{}, err
		}
		for _, hit := range raw.Hits {
			path, found := pages[hit.ID]
			if !found {
				continue
			}
			if _, own := ownerOf(path); !own {
				continue
			}
			hit.Path = path
			result.Total++
			if result.Total > offset && len(result.Hits) < limit {
				result.Hits = append(result.Hits, hit)
			}
		}
		if len(raw.Hits) < batch {
			break
		}
	}
	result.TookMillis = time.Since(start).Milliseconds()
	return result, nil
}

func readiness(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := state.Pool.Ping(ctx); err != nil {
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
	w.Header().Set("Cache-Control", "no-store")
	requestPath := "/" + strings.Trim(chi.URLParam(r, "*"), "/")
	// requestedPath keeps the raw request path for the redirect
	// matching: the unknown-host handling below may normalize
	// requestPath (legacy prefixed root) before the redirects run.
	requestedPath := requestPath
	site, err := s.resolveSite(r)
	if err != nil {
		slog.ErrorContext(r.Context(), "site lookup failed", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	matchedDomain := site != nil
	if !matchedDomain {
		site, err = s.State.Documents.DefaultSite(r.Context())
		if err != nil {
			slog.ErrorContext(r.Context(), "default site lookup failed", "error", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		// Optional redirect of unknown hosts to the main domain of the
		// default site (site setting, GET/HEAD only; POST keeps the
		// previous behavior). The host cannot equal the main domain —
		// that one matches resolveSite — so no loop is possible. The
		// scheme follows the request (http without TLS), like the
		// secondary-domain redirect.
		if site != nil && site.RedirectUnknownDomains && len(site.Domains) > 0 {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				if mainDomain, ok := mainDomainOf(site); ok && !strings.EqualFold(core.DomainHost(mainDomain), requestHost(r)) {
					scheme := "http://"
					if r.TLS != nil {
						scheme = "https://"
					}
					w.Header().Set("Cache-Control", "no-store")
					http.Redirect(w, r, scheme+mainDomain+requestPath, http.StatusFound)
					return
				}
			}
		}
		if r.Method == http.MethodPost && requestPath != "/" {
			http.NotFound(w, r)
			return
		}
		// Unknown domains render the default site: with a legacy
		// prefixed root the request path is ignored and the home page
		// shows; a "/" root sits above every path, so the requested
		// path resolves below it like on a matched domain.
		if site == nil || site.RootDocumentID == nil {
			requestPath = "/"
		} else if rootPath, rootErr := s.State.Documents.DocumentPath(r.Context(), *site.RootDocumentID); rootErr != nil || strings.TrimSuffix(rootPath, "/") != "" {
			requestPath = "/"
		}
	}
	// Redirect to the main domain (editor-style site setting): every
	// secondary domain sends the request to domains[0].
	if matchedDomain && site.RedirectToMainDomain && len(site.Domains) > 0 {
		if mainDomain, ok := mainDomainOf(site); ok && !strings.EqualFold(core.DomainHost(mainDomain), requestHost(r)) {
			if r.Method == http.MethodPost {
				http.Error(w, "form submissions require the main domain", http.StatusBadRequest)
				return
			}
			target := "http://" + mainDomain + requestPath
			if r.TLS != nil {
				target = "https://" + mainDomain + requestPath
			}
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
	}
	// Redirects (editor-style): evaluated before the
	// document resolution — exact source match, then regex on the
	// path (source type "path") or the whole URI (source type "uri"),
	// highest priority first. Passthrough serves the target document
	// content without changing the URL. The scope is the effective
	// site (matched domain or default site for unknown hosts) plus
	// the global entries.
	passthroughTo := ""
	if s.State.Redirects != nil {
		var siteID *int64
		if site != nil {
			siteID = &site.ID
		}
		redirect := s.resolveRedirect(r, siteID, requestedPath)
		// The redirect of a moved page ends when a page exists at the old
		// address again, for example after the start page changed.
		if redirect != nil && redirect.SourceType == "auto" {
			taken, err := s.pageAt(r.Context(), site, requestedPath)
			if err != nil {
				slog.ErrorContext(r.Context(), "page lookup failed", "error", err)
				http.Error(w, "internal server error", http.StatusInternalServerError)
				return
			}
			if taken {
				redirect = nil
			}
		}
		if redirect != nil {
			target := redirect.Target
			// Cross-site targets become absolute URLs with the main
			// domain of the target site.
			if redirect.TargetSiteID != nil && (site == nil || *redirect.TargetSiteID != site.ID) {
				target = s.crossSiteRedirectTarget(r, *redirect.TargetSiteID, target)
			}
			// Defense in depth: the admin API only stores local
			// targets, but a legacy/manual row must never turn into
			// an open redirect — invalid targets fall through to
			// normal routing instead of redirecting.
			if !validRedirectTarget(target) {
				slog.WarnContext(r.Context(), "redirect with invalid target ignored", "source", redirect.Source, "target", target)
			} else if redirect.Passthrough && targetSiteIDForPassthrough(redirect, site) {
				// Passthrough only for same-site document paths;
				// the normal flow below renders the target.
				if r.Method == http.MethodPost {
					http.NotFound(w, r)
					return
				}
				passthroughTo = redirect.Target
			} else {
				if r.Method == http.MethodPost {
					http.NotFound(w, r)
					return
				}
				status := int(redirect.StatusCode)
				if status != 301 && status != 302 && status != 303 && status != 307 && status != 308 {
					status = 301
				}
				http.Redirect(w, r, target, status)
				return
			}
		}
	}
	// Named routes (pattern → document): the
	// target document renders under the request URL; the placeholder
	// values join the query so the controller reads them with c.Param
	// and the template with .Doc.Query.
	routeDocumentPath := ""
	var routeVirtual *core.Document
	var routeMatch *routeInfo
	if passthroughTo == "" && s.State.StaticRoutes != nil {
		var routeSiteID *int64
		if site != nil {
			routeSiteID = &site.ID
		}
		route, values, routeErr := s.State.StaticRoutes.Match(r.Context(), routeSiteID, requestedPath)
		if routeErr != nil {
			slog.ErrorContext(r.Context(), "route lookup failed", "error", routeErr)
		} else if route != nil {
			matched := false
			if route.DocumentID != nil {
				if documentPath, err := s.State.Documents.DocumentPath(r.Context(), *route.DocumentID); err == nil {
					routeDocumentPath = documentPath
					matched = true
				}
			} else {
				// No document in the backend: the page controller and
				// view render a virtual, published page at this URL.
				language := "en"
				if site != nil && site.DefaultLanguage != "" {
					language = site.DefaultLanguage
				}
				// The controller's own template (key <controller>.<action>)
				// is the view unless the route names one.
				template := route.View
				if template == "" && route.Controller != "" {
					for _, info := range s.State.DocumentControllers.ControllersFor(themeSiteKey(site), "") {
						if info.Key == route.Controller {
							template = info.Template
							break
						}
					}
				}
				routeVirtual = &core.Document{
					Path: requestedPath, Key: route.Name, Type: core.DocumentTypeDocument,
					Template: template, Controller: route.Controller, Language: language, Published: true,
				}
				if site != nil {
					routeVirtual.SiteID = site.ID
				}
				matched = true
			}
			if matched {
				routeMatch = &routeInfo{Name: route.Name, Values: values, View: route.View}
				query := r.URL.Query()
				for name, value := range values {
					query.Set(name, value)
				}
				r = r.Clone(context.WithValue(r.Context(), routeCtxKey{}, *routeMatch))
				r.URL.RawQuery = query.Encode()
			}
		}
	}
	// Multi-site: on a site domain the path resolves below the site
	// root (Startseite); the direct path lookup stays the fallback.
	path := requestPath
	siteRootPath := ""
	if site != nil && site.RootDocumentID != nil {
		rootPath, err := s.State.Documents.DocumentPath(r.Context(), *site.RootDocumentID)
		if err != nil {
			slog.ErrorContext(r.Context(), "site root lookup failed", "error", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		// A "/" root maps the request path unchanged.
		siteRootPath = strings.TrimSuffix(rootPath, "/")
		path = siteRootPath
		if path == "" {
			path = requestPath
		} else if requestPath != "/" {
			path += requestPath
		}
	}
	if requestPath == "/" && (site == nil || site.RootDocumentID == nil) {
		http.NotFound(w, r)
		return
	}
	// Passthrough: the redirect target renders under the source URL —
	// the target is stored site-relative, so it rides below the site
	// root like a direct request would.
	if passthroughTo != "" {
		if site != nil && siteRootPath != "" && passthroughTo != "/" {
			path = siteRootPath + passthroughTo
		} else {
			path = passthroughTo
		}
	}
	if routeDocumentPath != "" {
		path = routeDocumentPath
	}
	// Public delivery uses its own read path: published-only, no rights.
	var (
		found bool
		live  *publishedDocument
	)
	if routeVirtual != nil {
		found, live = true, &publishedDocument{
			Document: routeVirtual, Path: routeVirtual.Path, Template: routeVirtual.Template,
			Language: routeVirtual.Language, Editables: []core.DocumentEditable{},
		}
	} else {
		found, live, err = s.loadPublished(r, path)
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "document render failed", "error", err)
		writePublicError(w, r, http.StatusInternalServerError)
		return
	}
	if !found {
		if r.Method == http.MethodPost {
			http.NotFound(w, r)
			return
		}
		if site != nil && s.writeSiteErrorDocument(w, r, site) {
			return
		}
		writePublicError(w, r, http.StatusNotFound)
		return
	}
	if routeVirtual == nil && s.lockedForeignPage(w, r, site, live.Document.Path) {
		return
	}
	// A folder has no page: visitors go on to its first one.
	if live.Document.Type == core.DocumentTypeFolder {
		target := ""
		if r.Method != http.MethodPost {
			if target, err = s.State.Documents.FolderTargetForSite(r.Context(), live.Document, site); err != nil {
				slog.ErrorContext(r.Context(), "folder target lookup failed", "error", err)
				http.Error(w, "internal server error", http.StatusInternalServerError)
				return
			}
		}
		if target != "" && target != requestPath {
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		if r.Method != http.MethodPost && site != nil && s.writeSiteErrorDocument(w, r, site) {
			return
		}
		writePublicError(w, r, http.StatusNotFound)
		return
	}
	// Link documents redirect to their resolved target (internal IDs
	// resolve at request time, so moves and renames keep working).
	if live.Document.Type == core.DocumentTypeLink {
		if r.Method == http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		target, err := s.State.Documents.LinkTargetForSite(r.Context(), live.Document, site)
		if err != nil {
			slog.ErrorContext(r.Context(), "link target lookup failed", "error", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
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
	warm, _ := r.Context().Value(warmKey{}).(*warmRequest)
	if warm != nil && (site == nil || site.ID != warm.site || live.Document.ID != warm.document) {
		return
	}
	// Only brick form discovery and POST need the editable rows up front.
	// For ordinary GETs a cache hit skips this query and the render.
	loadEditables := func() bool {
		if routeVirtual != nil {
			return true
		}
		rows, loadErr := s.State.Documents.ListEditablesPublished(r.Context(), live.Document.ID)
		if loadErr != nil {
			slog.ErrorContext(r.Context(), "document editables unavailable", "error", loadErr)
			writePublicError(w, r, http.StatusInternalServerError)
			return false
		}
		live.Editables = rows
		return true
	}
	early := r.Method == http.MethodPost || len(s.State.BrickSubmits) > 0
	var snapshot string
	if early && r.Method == http.MethodGet {
		snapshot = store.PageSnapshot(r.Context(), s.State.Pool)
	}
	if early && !loadEditables() {
		return
	}
	if r.Method == http.MethodPost {
		s.submitForm(w, r, live, site)
		return
	}
	form := &formView{}
	if flash, ok := s.readFlash(w, r); ok {
		if id, message, isBrick := splitBrickFlash(flash); isBrick {
			form.FlashBrick, form.BrickFlash = id, message
		} else {
			form.Flash = flash
		}
	}
	// A page has a form when its controller handles one or a placed
	// brick has a brick controller with Submit.
	hasForm := live.Document.Type == core.DocumentTypeDocument && (s.State.DocumentControllers.HasFormResolved(themeSiteKey(site), documentTemplate(live.Document), live.Document.Controller) || len(s.brickForms(live.Editables)) > 0)
	// Resolve the published revision, site-specific controller and placed
	// forms before looking up HTML. Never replay a visitor's cookies.
	doc := live.Document
	_, flowErr := r.Cookie(s.flowCookieName())
	share := matchedDomain && site != nil && doc.SiteID == site.ID && errors.Is(flowErr, http.ErrNoCookie) && doc.Type == core.DocumentTypeDocument &&
		routeMatch == nil && passthroughTo == "" && r.Method == http.MethodGet &&
		r.URL.RawQuery == "" && r.Header.Get("Authorization") == "" &&
		w.Header().Get("Set-Cookie") == "" && !hasForm &&
		!s.State.DocumentControllers.HasPageController(themeSiteKey(site), documentTemplate(doc), doc.Controller)
	if warm != nil && !share {
		return
	}
	cacheKey := ""
	if share {
		w.Header().Add("Vary", "Cookie")
		w.Header().Add("Vary", "Authorization")
		if doc.StaticEnabled {
			if warm == nil && s.serveStaticIfFresh(w, r, doc) {
				return
			}
		} else {
			cacheKey = s.ssrCacheKey(r, site, requestPath, doc)
		}
	}
	if cacheKey != "" && warm == nil {
		html, ok, readErr := s.readPageCache(r.Context(), cacheKey)
		if readErr != nil {
			// A slow optional cache must not delay the response twice.
			cacheKey = ""
		} else if ok {
			if html, fresh := s.currentHTML(r.Context(), html); fresh {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Cache-Control", "public, max-age=60")
				w.Header().Set("X-Tonkago-Cache", "hit")
				_, _ = w.Write([]byte(html))
				return
			}
		}
	}
	if share && (cacheKey != "" || doc.StaticEnabled) {
		if !early {
			snapshot = store.PageSnapshot(r.Context(), s.State.Pool)
		}
		r = r.WithContext(store.ObservePage(r.Context(), site.ID, doc.ID))
	}
	if !early && !loadEditables() {
		return
	}
	if hasForm {
		// The fresh token view must keep the message read above.
		flash, brickFlash, flashBrick := form.Flash, form.BrickFlash, form.FlashBrick
		form, err = s.issueForm(w, r, live.Document)
		if err != nil {
			slog.ErrorContext(r.Context(), "form token creation failed", "error", err)
			http.Error(w, "form protection unavailable", http.StatusServiceUnavailable)
			return
		}
		form.Flash, form.BrickFlash, form.FlashBrick = flash, brickFlash, flashBrick
	}
	response := controllersite.NewResponse()
	if share {
		r = r.WithContext(render.OnBrickAction(r.Context(), func() { share = false }))
	}
	html, renderErr := s.renderDocumentPage(r, live.Document, live.Editables, site, form, response)
	if renderErr == nil && response.Handled() {
		s.writeHandled(w, r, site, response)
		return
	}
	if renderErr != nil {
		// Missing theme template (the core ships no templates): the
		// site error document when configured, else a friendly 404.
		if errors.Is(renderErr, render.ErrTemplateMissing) {
			slog.Warn("document template missing", "path", live.Document.Path, "template", live.Document.Template)
			if site != nil && s.writeSiteErrorDocument(w, r, site) {
				return
			}
			writePublicError(w, r, http.StatusNotFound)
			return
		}
		slog.ErrorContext(r.Context(), "document render failed", "document_id", live.Document.ID, "error", renderErr)
		writePublicError(w, r, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if share && !response.Custom() && w.Header().Get("Set-Cookie") == "" {
		stored := trackedHTML(r.Context(), snapshot, html)
		if cacheKey != "" && stored != "" {
			cacheCtx, cancel := context.WithTimeout(r.Context(), pageCacheTimeout)
			err := s.State.Cache.Set(cacheCtx, cacheKey, stored, time.Duration(s.ssrTTL())*time.Second, "ssr")
			cancel()
			if err == nil {
				markStored(r.Context())
			}
		}
		if doc.StaticEnabled && stored != "" {
			s.storeStaticRendering(r.Context(), doc, stored)
		}
		w.Header().Set("Cache-Control", "public, max-age=60")
	}
	// Controller headers last: they win over the defaults above.
	for key, values := range response.Header() {
		w.Header()[http.CanonicalHeaderKey(key)] = values
	}
	w.WriteHeader(response.StatusCode())
	_, _ = w.Write([]byte(html))
}

type pageStamp struct {
	Generated *time.Time
	Snapshot  string
	Keys      []string
}

func trackedHTML(ctx context.Context, snapshot, html string) string {
	if snapshot == "" || html == "" {
		return ""
	}
	now := time.Now()
	stamp, err := json.Marshal(pageStamp{&now, snapshot, store.PageScopes(ctx)})
	if err != nil || len(stamp) > 65536 {
		return ""
	}
	return "<!-- deps " + string(stamp) + " -->\n" + html
}

func (s *SiteRenderer) currentHTML(ctx context.Context, value string) (string, bool) {
	header, body, ok := strings.Cut(value, " -->\n")
	if !ok || body == "" || len(header) > 65550 || !strings.HasPrefix(header, "<!-- deps ") {
		return "", false
	}
	var stamp pageStamp
	if json.Unmarshal([]byte(strings.TrimPrefix(header, "<!-- deps ")), &stamp) != nil {
		return "", false
	}
	return body, store.PageCurrent(ctx, s.State.Pool, stamp.Snapshot, stamp.Keys)
}

// staticRevision is the first line of a stored rendering. Every publish
// and settings change moves updated_at.
func staticRevision(document *core.Document) string {
	return "<!-- revision v3 " + strconv.FormatInt(document.UpdatedAt.UnixNano(), 10) + " -->\n"
}

// staticPageKey is the storage key of a document's static rendering.
func staticPageKey(documentID int64) string {
	return fmt.Sprintf("static-pages/%d.html", documentID)
}

// serveStaticIfFresh serves the stored static rendering while it is
// within its lifetime (0 = until the next publish clears it).
func (s *SiteRenderer) serveStaticIfFresh(w http.ResponseWriter, r *http.Request, document *core.Document) bool {
	if s.State.StaticPages == nil || document.StaticGeneratedAt == nil {
		return false
	}
	if document.StaticLifetimeMinutes > 0 {
		expires := document.StaticGeneratedAt.Add(time.Duration(document.StaticLifetimeMinutes) * time.Minute)
		if time.Now().After(expires) {
			return false
		}
	}
	reader, err := s.State.StaticPages.Open(r.Context(), staticPageKey(document.ID))
	if err != nil {
		return false
	}
	defer func() {
		if err := reader.Close(); err != nil {
			slog.WarnContext(r.Context(), "static page close failed", "error", err)
		}
	}()
	data, err := io.ReadAll(reader)
	if err != nil {
		return false
	}
	// A request that loaded the page before a publish may store its old
	// rendering afterwards: only the current revision counts.
	data, current := bytes.CutPrefix(data, []byte(staticRevision(document)))
	if !current {
		return false
	}
	html, fresh := s.currentHTML(r.Context(), string(data))
	if !fresh {
		return false
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	w.Header().Set("X-Tonkago-Cache", "static-hit")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, html)
	return true
}

// storeStaticRendering persists a freshly rendered page as the
// document's static rendering and stamps the generation time;
// failures only log (the response was already rendered dynamically).
func (s *SiteRenderer) storeStaticRendering(ctx context.Context, document *core.Document, html string) {
	if s.State.StaticPages == nil {
		return
	}
	if err := s.State.StaticPages.SaveKey(ctx, staticPageKey(document.ID), strings.NewReader(staticRevision(document)+html)); err != nil {
		slog.WarnContext(ctx, "static page store failed", "document", document.ID, "error", err)
		return
	}
	if err := s.State.Documents.MarkStaticGenerated(ctx, document.ID); err != nil {
		slog.WarnContext(ctx, "static page stamp failed", "document", document.ID, "error", err)
		return
	}
	markStored(ctx)
}

// writeSiteErrorDocument renders the site's error document
// (per-language error pages win via Accept-Language, the plain one
// is the fallback) as the 404 response; false when none is
// configured or renderable.
func (s *SiteRenderer) writeSiteErrorDocument(w http.ResponseWriter, r *http.Request, site *core.Site) bool {
	for _, errorID := range s.errorDocumentIDs(r, site) {
		errorDoc, errorEditables, err := s.State.Documents.PublishedDocumentWithEditables(r.Context(), errorID)
		if err != nil || errorDoc == nil {
			slog.Warn("error document unavailable", "id", errorID, "error", err)
			continue
		}
		errorHTML, renderErr := s.renderDocumentHTML(r, errorDoc, errorEditables, site, &formView{})
		if renderErr != nil {
			slog.Warn("error document render failed", "id", errorID, "error", renderErr)
			continue
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(errorHTML))
		return true
	}
	return false
}

// writePublicError renders a small styled error page for public
// delivery failures (no technical details; those stay in the logs).
// The language follows Accept-Language (German first).
func writePublicError(w http.ResponseWriter, r *http.Request, status int) {
	german := strings.HasPrefix(strings.ToLower(r.Header.Get("Accept-Language")), "de")
	lang := "en"
	title, heading, text := "Page not found", "Page not found", "The requested page could not be found."
	if status >= 500 {
		title, heading, text = "Something went wrong", "Something went wrong", "Loading the page failed. Please try again later."
	}
	if german {
		lang = "de"
		title, heading, text = "Seite nicht gefunden", "Seite nicht gefunden", "Die angeforderte Seite wurde nicht gefunden."
		if status >= 500 {
			title, heading, text = "Ein Fehler ist aufgetreten", "Ein Fehler ist aufgetreten", "Beim Laden der Seite ist ein Fehler aufgetreten. Bitte versuche es später erneut."
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "<!doctype html><html lang=%q><head><meta charset=\"utf-8\"><title>%s</title><style>body{font-family:system-ui,sans-serif;display:grid;place-items:center;min-height:100vh;margin:0;background:#f8fafc;color:#1e293b}.card{max-width:32rem;padding:2rem;text-align:center}h1{font-size:1.5rem}p{color:#475569}</style></head><body><main class=\"card\"><h1>%s</h1><p>%s</p></main></body></html>", lang, title, heading, text)
}

// ssrCacheKey scopes eligible requests to the current site and revision.
func (s *SiteRenderer) ssrCacheKey(r *http.Request, site *core.Site, requestPath string, doc *core.Document) string {
	if site == nil || s.State.Cache == nil || s.ssrTTL() <= 0 {
		return ""
	}
	return fmt.Sprintf("ssr:v3:%d:%d:%d:%s:%s", site.ID, doc.ID, doc.UpdatedAt.UnixNano(), requestHost(r), requestPath)
}

// ssrTTL returns the configured output cache TTL in seconds.
func (s *SiteRenderer) ssrTTL() int {
	return s.State.Config.SSRCacheTTL
}

// assetDownload serves the content of an asset for public link
// documents (editor-style asset links); publishing a link to an asset
// is the explicit act that makes it public.
// brickAssetFilePattern matches the declared brick asset file names.
var brickAssetFilePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]*\.(css|js)$`)

// brickAsset serves one css/js file that the brick's manifest declares
// next to render.html. Only declared files of registered brick types are
// served (whitelist), so the route cannot read arbitrary disk content.
func (s *SiteRenderer) brickAsset(w http.ResponseWriter, r *http.Request) {
	brickType := chi.URLParam(r, "brick_type")
	file := chi.URLParam(r, "file")
	if !brickAssetFilePattern.MatchString(file) {
		http.NotFound(w, r)
		return
	}
	if s.State.Bricks == nil {
		http.NotFound(w, r)
		return
	}
	definition, ok := s.State.Bricks.Type(brickType)
	if !ok {
		http.NotFound(w, r)
		return
	}
	declared := false
	for _, list := range [][]string{definition.CSS, definition.Scripts} {
		for _, candidate := range list {
			if candidate == file {
				declared = true
			}
		}
	}
	if !declared {
		http.NotFound(w, r)
		return
	}
	// Disk first (project override), then the bundle source the type
	// was registered from.
	path := filepath.Join(s.State.Config.BricksDir, brickType, file)
	content, err := os.ReadFile(path)
	if err != nil {
		var ok bool
		content, ok = s.State.Bricks.BrickAsset(brickType, file)
		if !ok {
			http.NotFound(w, r)
			return
		}
	}
	if strings.HasSuffix(file, ".css") {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		content = render.WrapBrickCSS(content)
	} else {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write(content)
}

func (s *SiteRenderer) assetDownload(w http.ResponseWriter, r *http.Request) {
	assetID, err := strconv.ParseInt(chi.URLParam(r, "asset_id"), 10, 64)
	if err != nil || assetID < 1 {
		http.NotFound(w, r)
		return
	}
	asset, reader, err := s.State.Assets.OpenContentPublic(r.Context(), assetID, service.AssetLinkSigned(s.State.Config.SessionSecret, service.AssetLinkContent, assetID, r.URL.Query()))
	if err != nil || reader == nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = reader.Close() }()
	httpsec.AssetHeaders(w.Header(), asset.MimeType, "", false)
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

// errorDocumentIDs orders the 404 candidates of a site: the error
// documents matching the Accept-Language header first (best match
// first), then the plain error document as fallback.
func (s *SiteRenderer) errorDocumentIDs(r *http.Request, site *core.Site) []int64 {
	var candidates []int64
	if len(site.ErrorDocuments) > 0 {
		for _, language := range parseAcceptLanguages(r.Header.Get("Accept-Language")) {
			if id, ok := site.ErrorDocuments[language]; ok {
				candidates = append(candidates, id)
			}
		}
	}
	if site.ErrorDocumentID != nil {
		candidates = append(candidates, *site.ErrorDocumentID)
	}
	return candidates
}

// parseAcceptLanguages splits the header into language codes (most
// preferred first), normalizing "de-DE" to both the base and full tag.
func parseAcceptLanguages(header string) []string {
	if strings.TrimSpace(header) == "" {
		return nil
	}
	type weighted struct {
		tag    string
		weight float64
	}
	var entries []weighted
	for _, part := range strings.Split(header, ",") {
		tag := strings.TrimSpace(part)
		weight := 1.0
		if semicolon := strings.Index(tag, ";"); semicolon >= 0 {
			parameter := strings.TrimSpace(tag[semicolon+1:])
			tag = strings.TrimSpace(tag[:semicolon])
			if strings.HasPrefix(parameter, "q=") {
				if value, err := strconv.ParseFloat(strings.TrimPrefix(parameter, "q="), 64); err == nil {
					weight = value
				}
			}
		}
		if tag == "" || tag == "*" {
			continue
		}
		entries = append(entries, weighted{tag: strings.ToLower(tag), weight: weight})
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].weight > entries[j].weight })
	var languages []string
	seen := map[string]bool{}
	for _, entry := range entries {
		// Both the full tag (de-ch) and the base language (de) match a
		// configured error document.
		for _, candidate := range []string{entry.tag, strings.SplitN(entry.tag, "-", 2)[0]} {
			if !seen[candidate] {
				seen[candidate] = true
				languages = append(languages, candidate)
			}
		}
	}
	return languages
}

// resolveSite matches the request host against the site domains.
func (s *SiteRenderer) resolveSite(r *http.Request) (*core.Site, error) {
	return s.State.Documents.FindSiteByHost(r.Context(), requestHost(r))
}

// themeSiteKey is the theme resolver key for a resolved site
// ("" = default theme).
func themeSiteKey(site *core.Site) string {
	if site == nil {
		return ""
	}
	return site.Key
}

// requestHost returns the host of the request without the port.
func requestHost(r *http.Request) string {
	host := r.Host
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		host = parsed
	} else {
		host = strings.Trim(host, "[]")
	}
	return strings.ToLower(host)
}

// mainDomainOf returns the main domain (first entry, with its port when
// it names one) of a site; ok is false without one.
func mainDomainOf(site *core.Site) (string, bool) {
	if len(site.Domains) == 0 {
		return "", false
	}
	return site.Domains[0], site.Domains[0] != ""
}

// makeSnippetResolver renders snippet/renderlet targets for public
// pages: documents through their templates (live editables), objects
// through objects/<class>.html when the theme provides one.
func (s *SiteRenderer) makeSnippetResolver(site *core.Site, languages render.LanguageSupport, reads *pageReads) render.SnippetResolver {

	depth := 0
	// A depth limit alone lets self-referencing snippets fan out
	// exponentially (5 levels × n references); the page gets a total
	// budget and a target already on the render stack renders empty.
	total := 0
	const maxSnippetRenders = 100
	active := map[string]bool{}
	var resolver render.SnippetResolver
	resolver = func(ctx context.Context, kind string, id int64) (string, bool, error) {
		key := kind + ":" + strconv.FormatInt(id, 10)
		if depth >= 5 || total >= maxSnippetRenders || active[key] {
			return "", false, nil
		}
		depth++
		total++
		active[key] = true
		defer func() { depth--; delete(active, key) }()
		templates, err := s.Themes.Engine(themeSiteKey(site))
		if err != nil {
			return "", false, err
		}
		if kind == "object" {
			summary, err := reads.ObjectForTemplate(ctx, &id, "")
			if err != nil {
				return "", false, err
			}
			if summary == nil {
				return "", false, nil
			}
			entryData := map[string]any{}
			_ = json.Unmarshal(summary.Data, &entryData)
			subView := render.NewDocumentView(ctx, nil, s.State.Bricks, s.State.Editables, s.assetURLs(ctx), false, reads)
			subView.SetSourcedSelectResolver(s.State.Objects.ResolveSourcedSelects)
			reads.bind(subView)
			subView.SetSnippetResolver(resolver)
			html, err := templates.Render("objects/"+summary.ClassKey+".html", map[string]any{"Object": entryData, "Data": entryData, "Doc": subView})
			if errors.Is(err, render.ErrTemplateMissing) {
				return "", false, nil
			}
			if err != nil {
				return "", false, err
			}
			return html, true, nil
		}
		document, err := reads.document(ctx, id)
		if err != nil {
			if errors.Is(err, core.ErrNotFound) {
				return "", false, nil
			}
			return "", false, err
		}
		if document == nil || !document.Published {
			return "", false, nil
		}
		editables, err := reads.editables(ctx, id)
		if err != nil {
			return "", false, err
		}
		templateName := document.Template
		if templateName == "" {
			templateName = "site/documents/default.html"
		}
		subView := render.NewDocumentView(ctx, editables, s.State.Bricks, s.State.Editables, s.assetURLs(ctx), false, reads)
		if site != nil {
			service.BindTrees(ctx, s.State, subView, site.ID, nil)
		}
		subView.SetSourcedSelectResolver(s.State.Objects.ResolveSourcedSelects)
		reads.bind(subView)
		subView.SetSnippetResolver(resolver)
		support := languages
		if document.Language != languages.Language {
			support = s.languageSupport(ctx, document.Language)
		}
		subView.SetLanguageSupport(support)
		subView.SetTranslationRecorder(s.State.Settings.RecordTranslation)
		navigation, err := s.State.Documents.NavigationForSite(ctx, document, site)
		if err != nil {
			return "", false, err
		}
		data := map[string]any{
			"Document": map[string]any{
				"ID": document.ID, "Path": document.Path, "Title": document.SeoTitle,
				"NavName": document.NavName, "Language": document.Language, "Published": document.Published,
			},
			"Doc":        subView,
			"Navigation": navigation,
			"Subject":    document.EmailSubject,
			"Data":       map[string]any{},
			"Form":       map[string]any{"Token": "", "Preview": false, "Values": url.Values{}, "Errors": map[string]string{}},
			"SiteName":   s.State.Settings.ValueOf(ctx, "site_name"),
			"Year":       time.Now().Format("2006"),
		}
		pageName := templateName
		layoutName := "site/layout.html"
		if resolution := s.State.DocumentControllers.ResolveFor(themeSiteKey(site), templateName, document.Controller); resolution.View != "" || resolution.Layout != "" {
			if resolution.View != "" {
				pageName = resolution.View
			}
			if resolution.Layout != "" {
				layoutName = resolution.Layout
			}
		}
		var html string
		if document.Type == core.DocumentTypeEmail && strings.HasPrefix(templateName, "site/emails/") {
			html, err = templates.Render(templateName, data)
		} else {
			html, err = templates.RenderLayout(layoutName, pageName, data)
		}
		if errors.Is(err, render.ErrTemplateMissing) {
			return "", false, nil
		}
		if err != nil {
			return "", false, err
		}
		return html, true, nil
	}
	return resolver
}

// languageSupport assembles the render language resolution (§5.2):
// fallback chains, translation texts of the chain and the debug flag.
func (s *SiteRenderer) loadLanguage(ctx context.Context, language string) render.LanguageSupport {
	languages, err := s.State.Languages.List(ctx)
	if err != nil {
		return render.LanguageSupport{Language: language, LoadError: fmt.Errorf("load languages: %w", err)}
	}
	debug, err := s.State.Settings.ReadValue(ctx, "translations.debug")
	if err != nil {
		return render.LanguageSupport{Language: language, LoadError: err}
	}
	return render.BuildLanguageSupport(languages,
		func(code string) ([]core.Translation, error) {
			return s.State.Settings.TranslationsByLanguage(ctx, code)
		},
		func(string) string { return debug },
		language,
	)
}

// writeHandled answers with the redirect or 404 of a page controller.
func (s *SiteRenderer) writeHandled(w http.ResponseWriter, r *http.Request, site *core.Site, response *controllersite.Response) {
	if target, status, ok := response.RedirectTarget(); ok {
		if !controllersite.ValidRedirect(target) {
			slog.ErrorContext(r.Context(), "page controller redirect refused", "target", target)
			writePublicError(w, r, http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, target, status)
		return
	}
	if site != nil && s.writeSiteErrorDocument(w, r, site) {
		return
	}
	writePublicError(w, r, http.StatusNotFound)
}

// renderDocumentHTML renders one published document into HTML (the
// caller writes it and may cache the result). Controller response
// controls (redirect, 404) are ignored here: previews and error
// documents always render the page.
func (s *SiteRenderer) renderDocumentHTML(r *http.Request, document *core.Document, editables []core.DocumentEditable, site *core.Site, form *formView) (string, error) {
	return s.renderDocumentPage(r, document, editables, site, form, nil)
}

// renderDocumentPage renders a document; with a non-nil response the
// page controller may replace the page (redirect, 404: the HTML is
// then empty and the caller answers from the response), set status
// and headers, or pick another view/layout.
func (s *SiteRenderer) renderDocumentPage(r *http.Request, document *core.Document, editables []core.DocumentEditable, site *core.Site, form *formView, response *controllersite.Response) (string, error) {
	honorResponse := response != nil
	if response == nil {
		response = controllersite.NewResponse()
	}
	// Link values are stored as references; the target's current URL is
	// looked up here, for this site (rich-text hrefs were resolved on save).
	resolved, resolveErr := core.ResolveLinkValues(editables, s.State.Documents.ReferenceResolver(r.Context(), site))
	if resolveErr != nil {
		return "", resolveErr
	}
	editables = resolved
	templateName := document.Template
	if templateName == "" {
		templateName = "site/documents/default.html"
	}

	page := templateName
	layout := "site/layout.html"
	if resolution := s.State.DocumentControllers.ResolveFor(themeSiteKey(site), templateName, document.Controller); resolution.View != "" || resolution.Layout != "" {
		if resolution.View != "" {
			page = resolution.View
		}
		if resolution.Layout != "" {
			layout = resolution.Layout
		}
	}
	route, hasRoute := r.Context().Value(routeCtxKey{}).(routeInfo)
	if hasRoute && route.View != "" {
		page = route.View
	}
	siteName := ""
	if site != nil && site.Name != "" {
		siteName = site.Name
	} else {
		siteName = s.State.Settings.ValueOf(r.Context(), "site_name")
	}
	navigation, err := s.State.Documents.NavigationForSite(r.Context(), document, site)
	if err != nil {
		return "", fmt.Errorf("site navigation: %w", err)
	}
	reads := s.newPageReads()
	assetURL := s.assetURLs(r.Context())
	view := render.NewDocumentView(r.Context(), editables, s.State.Bricks, s.State.Editables, assetURL, false, reads)
	if site != nil {
		service.BindTrees(r.Context(), s.State, view, site.ID, nil)
	}
	view.SetLayoutAssets(s.layoutAssets(themeSiteKey(site)))
	view.SetThemeAssets(render.ThemeAssets(s.State.Config.ThemesDir))
	view.SetSourcedSelectResolver(s.State.Objects.ResolveSourcedSelects)
	s.configureSeo(r, view, document, site, siteName)
	view.SetRequest(r.URL.Path, r.URL.Query())
	if hasRoute {
		view.SetRoute(route.Name, route.Values)
	}
	if s.State.QuantityValues != nil {
		units := s.State.QuantityValues
		ctx := r.Context()
		cache := map[string]*render.QuantityUnit{}
		view.SetQuantityLookup(func(id string) *render.QuantityUnit {
			if unit, ok := cache[id]; ok {
				return unit
			}
			var found *render.QuantityUnit
			if row := units.Unit(ctx, id); row != nil {
				found = &render.QuantityUnit{ID: row.ID, Abbreviation: row.Abbreviation, Name: row.Name, BaseUnit: row.BaseUnit, Factor: row.Factor, Offset: row.Offset}
			}
			cache[id] = found
			return found
		})
	}
	if s.State.StaticRoutes != nil {
		var routeSiteID *int64
		if site != nil {
			routeSiteID = &site.ID
		}
		routes := s.State.StaticRoutes
		view.SetRouteBuilder(func(name string, values map[string]string) (string, error) {
			return routes.Build(r.Context(), routeSiteID, name, values)
		})
	}
	languages := s.languageSupport(r.Context(), document.Language)
	view.SetLanguageSupport(languages)
	if form != nil {
		security, _ := s.formSecurity()
		var guard formview.Security
		if security != nil {
			guard = security
		}
		form.Configure(siteform.Locale{Language: document.Language, Translate: func(key string) string {
			return languages.Lookup("messages", key)
		}, TranslateIn: languages.Lookup}, guard, s.State.Captcha.Current(r.Context()).Widget())
	}
	// path()/url() for templates: the URL service resolves ids with
	// one source for scheme and domain rules; the site context is
	// the site serving this request.
	if s.State.URLs != nil {
		urls := s.State.URLs
		currentSite := site
		view.SetURLResolver(func(ctx context.Context, documentID int64, absolute bool) (string, error) {
			return urls.Document(ctx, documentID, absolute)
		})
		view.SetSiteURLBuilder(func(path string, absolute bool) string {
			return urls.ForSite(currentSite, path, absolute)
		})
	}
	if s.State.WebsiteSettings != nil {
		// Website settings resolve against the site serving this
		// request (site row wins over the global row).
		settings := s.State.WebsiteSettings
		var siteID *int64
		if site != nil {
			siteID = &site.ID
		}
		view.SetWebsiteResolver(func(ctx context.Context, name string) (string, string, error) {
			row, err := settings.FindForRender(ctx, siteID, name)
			if err != nil || row == nil {
				return "", "", err
			}
			return row.Value, row.Type, nil
		})
	}
	// No translation recorder on the public path: recording missing
	// keys from anonymous renders would let request-derived keys
	// create unbounded translation rows (recording stays in previews).
	reads.bind(view)
	view.SetDocumentTranslations(func(ctx context.Context) ([]core.Document, error) {
		return s.State.Documents.PublishedTranslations(ctx, document.ID)
	})
	view.SetAssetByPath(func(ctx context.Context, path string) (*core.Asset, error) {
		if s.State.Assets == nil {
			return nil, fmt.Errorf("asset service unavailable")
		}
		asset, err := s.State.Assets.GetByPath(ctx, core.UserAccess{IsAdmin: true}, path)
		if err != nil || asset == nil || asset.Type == core.AssetTypeFolder {
			return asset, err
		}
		public, err := s.State.Assets.HasPublicReference(ctx, asset.ID)
		if err != nil {
			return nil, err
		}
		if !public {
			return nil, nil
		}
		return asset, nil
	})
	view.SetSnippetResolver(s.makeSnippetResolver(site, languages, reads))
	view.SetImageRegionSupport(service.ImageRegionSupport(s.State, s.State.Config.SessionSecret, "thumb"))
	view.SetResponsiveAssetSources(func(ctx context.Context, assetID, thumbnail string) (render.AssetSources, error) {
		if thumbnail == "" {
			thumbnail = "thumb"
		}
		if s.State.Thumbnails == nil {
			return render.AssetSources{}, fmt.Errorf("thumbnail config service unavailable")
		}
		config, err := reads.thumbnail(ctx, thumbnail)
		if err != nil {
			return render.AssetSources{}, fmt.Errorf("get thumbnail config %q: %w", thumbnail, err)
		}
		if config == nil {
			return render.AssetSources{}, fmt.Errorf("thumbnail config %q not found", thumbnail)
		}
		id, err := strconv.ParseInt(assetID, 10, 64)
		if err != nil || id < 1 {
			return render.AssetSources{}, fmt.Errorf("invalid thumbnail asset ID %q", assetID)
		}
		asset, err := reads.asset(ctx, id)
		if err != nil {
			return render.AssetSources{}, fmt.Errorf("get thumbnail asset: %w", err)
		}
		if asset == nil || asset.Type != core.AssetTypeImage {
			return render.AssetSources{}, fmt.Errorf("thumbnail image %d not found", id)
		}
		baseURL := assetURL(assetID, thumbnail)
		densitySet := func(url string) string {
			return service.AddQuery(url, "density=1") + " 1x, " + service.AddQuery(url, "density=2") + " 2x"
		}
		result := render.AssetSources{}
		if service.AutomaticThumbnailDensity(*config, -1, *asset) {
			result.SrcSet = densitySet(baseURL)
		}
		sources := make([]editabletypes.AssetSource, 0, len(config.Responsive))
		for index, variant := range config.Responsive {
			variantURL := service.AddQuery(baseURL, "variant="+strconv.Itoa(index))
			srcset := ""
			if service.AutomaticThumbnailDensity(*config, index, *asset) {
				srcset = densitySet(variantURL)
			}
			sources = append(sources, editabletypes.AssetSource{
				Media:  variant.Media,
				URL:    variantURL,
				SrcSet: srcset,
			})
		}
		result.Sources = sources
		return result, nil
	})
	view.SetVideoThumbnailSources(func(ctx context.Context, assetID int64, configName string) ([]render.VideoSource, string, error) {
		if s.State.VideoThumbnails == nil {
			return nil, "", fmt.Errorf("video thumbnail service unavailable")
		}
		config, err := s.State.VideoThumbnails.GetByName(ctx, configName)
		if err != nil {
			return nil, "", fmt.Errorf("get video thumbnail config %q: %w", configName, err)
		}
		if config == nil {
			return nil, "", fmt.Errorf("video thumbnail config %q not found", configName)
		}
		renditions, err := s.State.VideoThumbnails.Renditions(ctx, core.UserAccess{IsAdmin: true}, assetID, configName)
		if err != nil {
			return nil, "", fmt.Errorf("list video renditions: %w", err)
		}
		base := service.AssetLinkSigner(ctx, s.State.Assets, s.State.Config.SessionSecret)(
			"/video-thumb/"+configName+"/"+strconv.FormatInt(assetID, 10), service.AssetLinkVideo(configName), assetID)
		sources := make([]render.VideoSource, 0, len(renditions))
		poster := ""
		for _, rendition := range renditions {
			if rendition.Status != "done" {
				continue
			}
			url := base
			if rendition.Variant >= 0 {
				url = service.AddQuery(base, "variant="+strconv.Itoa(rendition.Variant))
			}
			sources = append(sources, render.VideoSource{
				Media: rendition.Media, URL: url,
				Type: videoMimeType(rendition.Format),
			})
			if rendition.Variant == -1 && rendition.PosterKey != "" {
				poster = service.AddQuery(base, "poster=1")
			}
		}
		return sources, poster, nil
	})
	view.SetAssetFolderImages(func(ctx context.Context, id int64) ([]int64, error) {
		if s.State.Assets == nil {
			return nil, fmt.Errorf("asset service unavailable")
		}
		return s.State.Assets.PublicFolderImages(ctx, id)
	})
	view.SetAssetFolderAssets(func(ctx context.Context, id int64, recursive bool, kind string) ([]core.Asset, error) {
		if s.State.Assets == nil {
			return nil, fmt.Errorf("asset service unavailable")
		}
		return s.State.Assets.PublicFolderAssets(ctx, id, recursive, kind)
	})
	properties := render.PageLookup(func(ctx context.Context, id int64) ([]core.ElementProperty, error) {
		return s.State.ElementExtras.ListProperties(ctx, core.UserAccess{IsAdmin: true}, "document", id, document.Path)
	})
	view.SetPropertyResolver(func(ctx context.Context, key string) (*render.PropertyValue, error) {
		if s.State.ElementExtras == nil {
			return nil, fmt.Errorf("element extras unavailable")
		}
		admin := core.UserAccess{IsAdmin: true}
		props, err := properties(ctx, document.ID)
		if err != nil {
			return nil, err
		}
		var found *core.ElementProperty
		for i := range props {
			if props[i].Key == key {
				found = &props[i]
				break
			}
		}
		if found == nil {
			return nil, nil
		}
		value := &render.PropertyValue{
			Key: found.Key, Type: found.Type, Data: found.Data, Inheritable: found.Inheritable,
		}
		id, ok := render.ParsePropertyID(found.Data)
		if !ok {
			return value, nil
		}
		value.ID = id
		switch found.Type {
		case "document":
			target, err := reads.document(ctx, id)
			if err != nil || target == nil || !target.Published {
				return value, nil
			}
			value.Path = target.Path
			value.IsFolder = target.Type == core.DocumentTypeFolder
			if value.IsFolder {
				children, err := reads.children(ctx, id)
				if err == nil {
					for _, child := range children {
						if !child.Published {
							continue
						}
						value.Children = append(value.Children, render.PropertyChild{
							ID: child.ID, Key: child.Key, Path: child.Path, Type: child.Type, Published: child.Published,
						})
					}
				}
			}
		case "asset":
			if s.State.Assets == nil {
				return value, nil
			}
			target, err := reads.asset(ctx, id)
			if err != nil || target == nil {
				return value, nil
			}
			if target.Type != core.AssetTypeFolder {
				if ok, _ := s.State.Assets.PageMayShow(ctx, id); !ok {
					return value, nil
				}
			}
			value.Path = target.Path
			value.IsFolder = target.Type == core.AssetTypeFolder
			if value.IsFolder {
				children, err := s.State.Assets.ListChildren(ctx, admin, id)
				if err == nil {
					for _, child := range children {
						if child.Type != core.AssetTypeFolder {
							if ok, _ := s.State.Assets.PageMayShow(ctx, child.ID); !ok {
								continue
							}
						}
						value.Children = append(value.Children, render.PropertyChild{
							ID: child.ID, Key: child.Filename, Path: child.Path, Type: child.Type,
						})
					}
				}
			}
		case "object":
			if s.State.Objects == nil {
				return value, nil
			}
			target, err := s.State.Objects.Get(ctx, admin, id)
			if err != nil || target == nil || !target.Published {
				return value, nil
			}
			value.Path = target.Path
			value.IsFolder = target.Type == core.ObjectTypeFolder
			if value.IsFolder {
				children, err := s.State.Objects.ListChildren(ctx, admin, id)
				if err == nil {
					for _, child := range children {
						if !child.Published {
							continue
						}
						value.Children = append(value.Children, render.PropertyChild{
							ID: child.ID, Key: child.Key, Path: child.Path, Type: child.Type, Published: child.Published,
						})
					}
				}
			}
		}
		return value, nil
	})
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
		"Doc":        view,
		"SiteName":   siteName,
		"Navigation": navigation,
		"Form":       form,
		"Year":       time.Now().Format("2006"),
	}
	view.SetBrickForm(brickFormState(form))
	if document.Type == core.DocumentTypeDocument {
		controllerEditables, controllerBricks := service.ControllerEditableData(editables)
		content := service.NewPageContent(s.State.Objects, s.State.Assets, s.State.Documents, s.State.Dependencies, document.Language)
		controllerData, controllerErr := s.State.DocumentControllers.ExecuteResolved(r.Context(), themeSiteKey(site), templateName, document.Controller, controllersite.DocumentRequest{
			Tree:       view.Tree,
			Translate:  view.Translation().Translate,
			DocumentID: document.ID, Path: document.Path, Language: document.Language, SiteKey: themeSiteKey(site), Query: r.URL.Query(),
			Document: s.controllerDocumentInfo(r.Context(), site, templateName, document),
			Response: response,
			Objects:  content.Objects, Assets: content.Assets, Documents: content.Documents,
			Flows:     s.loadFlows(r, s.readFlowIDs(r)),
			Editables: controllerEditables, Bricks: controllerBricks, AssetLink: s.assetURLs(r.Context()),
		})
		if controllerErr != nil {
			return "", controllerErr
		}
		data["Controller"] = controllerData
		if form != nil {
			form.Attach(response.Forms())
		}
		if honorResponse && response.Handled() {
			return "", nil
		}
		if view := response.View(); view != "" {
			if !controllersite.ValidView(view) {
				return "", fmt.Errorf("page controller: invalid view %q", view)
			}
			page = view
		}
		if override := response.Layout(); override != "" {
			if !controllersite.ValidView(override) {
				return "", fmt.Errorf("page controller: invalid layout %q", override)
			}
			layout = override
		}
	}
	templates, err := s.Themes.Engine(themeSiteKey(site))
	if err != nil {
		return "", err
	}
	html, err := templates.RenderLayout(templates.LayoutFor(layout, page), page, data)
	if err != nil {
		return "", fmt.Errorf("render layout %s: %w", page, err)
	}
	return html, nil
}

// controllerDocumentInfo describes the document for page controllers;
// properties are loaded only when a controller will run.
func (s *SiteRenderer) controllerDocumentInfo(ctx context.Context, site *core.Site, templateName string, document *core.Document) controllersite.DocumentInfo {
	info := controllersite.DocumentInfo{
		ID: document.ID, Key: document.Key, Path: document.Path, Type: document.Type,
		Template: templateName, Language: document.Language, Title: document.SeoTitle,
		Description: document.SeoDescription, NavName: document.NavName,
		Properties: map[string]string{},
	}
	if s.State.ElementExtras == nil || !s.State.DocumentControllers.HasPageController(themeSiteKey(site), templateName, document.Controller) {
		return info
	}
	props, err := s.State.ElementExtras.ListProperties(ctx, core.UserAccess{IsAdmin: true}, "document", document.ID, document.Path)
	if err != nil {
		return info
	}
	for _, prop := range props {
		info.Properties[prop.Key] = prop.Data
	}
	return info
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
	return true, &publishedDocument{
		Document: document,
		ID:       document.ID,
		Path:     document.Path,
		Template: document.Template,
		Language: document.Language,
		SeoTitle: document.SeoTitle,
		NavName:  document.NavName,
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
	variantIndex := -1
	if rawVariant := r.URL.Query().Get("variant"); rawVariant != "" {
		variantIndex, err = strconv.Atoi(rawVariant)
		if err != nil || variantIndex < 0 {
			http.NotFound(w, r)
			return
		}
	}
	density := 0.0
	switch r.URL.Query().Get("density") {
	case "":
	case "1":
		density = 1
	case "2":
		density = 2
	default:
		http.NotFound(w, r)
		return
	}
	region, err := service.ParseThumbnailRegion(s.State.Config.SessionSecret, assetID, configName, r.URL.Query())
	if err != nil {
		http.NotFound(w, r)
		return
	}
	// Public thumbnails only render images of image type; the full
	// content stays behind the session.
	key, mimeType, reader, renderErr := s.State.Assets.ThumbnailPublicRendition(r.Context(), assetID, *config, variantIndex, density, region, service.AssetLinkSigned(s.State.Config.SessionSecret, service.AssetLinkThumbnail(configName), assetID, r.URL.Query()))
	if renderErr != nil {
		slog.WarnContext(r.Context(), "public thumbnail not served", "asset_id", assetID, "config", configName, "variant", variantIndex, "error", renderErr)
		http.NotFound(w, r)
		return
	}
	defer func() { _ = reader.Close() }()
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	downloadable := config.Downloadable
	if variantIndex >= 0 && variantIndex < len(config.Responsive) {
		if override := config.Responsive[variantIndex].Options; override != nil && override.Downloadable != nil {
			downloadable = *override.Downloadable
		}
	}
	if downloadable {
		extension := map[string]string{
			"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif",
			"image/webp": ".webp", "image/tiff": ".tiff", "image/avif": ".avif",
		}[mimeType]
		if extension == "" {
			extension = ".img"
		}
		w.Header().Set("Content-Disposition", `attachment; filename="thumbnail`+extension+`"`)
	}
	if httpsec.ThumbnailNotModified(w, r, key) {
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, reader)
}

// videoThumbnail serves one publicly rendered video rendition. Like
// image thumbnails it only serves assets a published document
// references; unpublished renditions stay behind the session.
func (s *SiteRenderer) videoThumbnail(w http.ResponseWriter, r *http.Request) {
	configName := chi.URLParam(r, "config")
	assetID, err := strconv.ParseInt(chi.URLParam(r, "asset_id"), 10, 64)
	if err != nil || assetID < 1 || s.State.VideoThumbnails == nil {
		http.NotFound(w, r)
		return
	}
	variant := -1
	if raw := r.URL.Query().Get("variant"); raw != "" {
		variant, err = strconv.Atoi(raw)
		if err != nil || variant < 0 {
			http.NotFound(w, r)
			return
		}
	}
	// Same visibility rule as image thumbnails and public asset
	// content: a published document or a signed link.
	_, content, err := s.State.Assets.OpenContentPublic(r.Context(), assetID, service.AssetLinkSigned(s.State.Config.SessionSecret, service.AssetLinkVideo(configName), assetID, r.URL.Query()))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if content != nil {
		_ = content.Close()
	}
	var mimeType string
	var reader io.ReadCloser
	var renderErr error
	if r.URL.Query().Get("poster") == "1" {
		mimeType = "image/jpeg"
		reader, renderErr = s.State.VideoThumbnails.OpenPosterPublic(r.Context(), assetID, configName, variant)
	} else {
		mimeType, reader, renderErr = s.State.VideoThumbnails.OpenRenditionPublic(r.Context(), assetID, configName, variant)
	}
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

func videoMimeType(format string) string {
	if format == "webm" {
		return "video/webm"
	}
	return "video/mp4"
}

// assetURLs is publicAssetURL for one page render: files of
// published objects get a signed address.
func (s *SiteRenderer) assetURLs(ctx context.Context) render.AssetURL {
	sign := service.AssetLinkSigner(ctx, s.State.Assets, s.State.Config.SessionSecret)
	return func(assetID, thumbnail string) string {
		address := publicAssetURL(assetID, thumbnail)
		id, err := strconv.ParseInt(assetID, 10, 64)
		if err != nil {
			return address
		}
		target := service.AssetLinkContent
		if thumbnail != render.AssetContentURL {
			target = service.AssetLinkThumbnail(cmp.Or(thumbnail, "thumb"))
		}
		return sign(address, target, id)
	}
}

// publicAssetURL serves the cached thumbnail for the public site; the
// named thumbnail config is respected when the template asks for one.
func publicAssetURL(assetID, thumbnail string) string {
	if thumbnail == render.AssetContentURL {
		return "/asset/" + assetID
	}
	if thumbnail == "" {
		thumbnail = "thumb"
	}
	return "/thumb/" + thumbnail + "/" + assetID
}

// routeCtxKey carries the matched named route to the page render.
type routeCtxKey struct{}

// routeInfo is the matched route: name, placeholder values and the
// explicit view of a route without document.
type routeInfo struct {
	Name   string
	Values map[string]string
	View   string
}
