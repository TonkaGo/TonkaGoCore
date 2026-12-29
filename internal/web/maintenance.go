package web

import (
	"encoding/json"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/httpsec"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/go-chi/chi/v5"
)

const (
	// maintenanceTemplate is the optional page of the theme.
	maintenanceTemplate = "site/maintenance.html"
	// maintenanceRefresh is how often an open page looks for the website.
	maintenanceRefresh = 30
	maintenanceMaxWait = 24 * time.Hour
)

// maintenanceView is what site/maintenance.html receives. The page of a
// document is not available: the database may be offline during an update.
type maintenanceView struct {
	Language string
	Title    string
	Text     string
	SiteName string
	// Until is the announced end in UTC, zero without one or when it is over.
	Until time.Time
	// EndText is "Expected end:" in the language of the page, End the date
	// that the browser shows in the time zone of the visitor.
	EndText string
	End     template.HTML
	// Refresh is the number of seconds until the page should load again.
	Refresh int
}

var maintenanceTexts = map[string]struct{ title, text, end string }{
	"de": {"Wir sind gleich zurück", "Diese Website wird gerade gewartet. Bitte versuche es in Kürze noch einmal.", "Voraussichtliches Ende:"},
	"en": {"We will be right back", "This website is down for maintenance. Please try again shortly.", "Expected end:"},
	"es": {"Volvemos enseguida", "Este sitio web está en mantenimiento. Vuelve a intentarlo en unos minutos.", "Fin previsto:"},
	"fr": {"Nous revenons bientôt", "Ce site est en cours de maintenance. Veuillez réessayer dans quelques instants.", "Fin prévue :"},
	"it": {"Torniamo subito", "Questo sito è in manutenzione. Riprova tra qualche minuto.", "Fine prevista:"},
}

var maintenancePage = template.Must(template.New("maintenance").Parse(`<!doctype html>
<html lang="{{ .Language }}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex"><meta http-equiv="refresh" content="{{ .Refresh }}"><title>{{ .Title }}</title>
<style>body{font-family:system-ui,sans-serif;display:grid;place-items:center;min-height:100vh;margin:0;background:#f8fafc;color:#1e293b}main{max-width:34rem;padding:2rem;text-align:center}h1{font-size:1.75rem;margin:0 0 .75rem}p{color:#475569;line-height:1.6;white-space:pre-line;overflow-wrap:anywhere}</style></head>
<body><main><h1>{{ .Title }}</h1><p>{{ .Text }}</p>{{ if .End }}<p>{{ .EndText }} {{ .End }}</p>{{ end }}</main></body></html>
`))

// whenOpen answers with the maintenance page while the website is locked.
// Files, health checks, share links and the public routes of bundles (payment
// notifications, unsubscribing) stay reachable.
func (s *SiteRenderer) whenOpen(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.State == nil || s.State.Maintenance == nil {
			next(w, r)
			return
		}
		site, err := s.resolveSite(r)
		if err == nil && site == nil {
			site, err = s.State.Documents.DefaultSite(r.Context())
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "site lookup failed", "error", err)
			w.Header().Set("Cache-Control", "no-store")
			writePublicError(w, r, http.StatusInternalServerError)
			return
		}
		siteID := int64(0)
		if site != nil {
			siteID = site.ID
		}
		lock := s.State.Maintenance.Active(r.Context(), siteID)
		if lock == nil || (s.State.MaintenanceBypass != nil && s.State.MaintenanceBypass(r, site)) {
			next(w, r)
			return
		}
		writeMaintenance(w, r, s.Themes, site, lock)
	}
}

// lockedForeignPage answers with the maintenance page when the document
// belongs to another website that is locked: a website that starts at the
// top page also reaches the pages of the websites below it.
func (s *SiteRenderer) lockedForeignPage(w http.ResponseWriter, r *http.Request, site *core.Site, path string) bool {
	if !s.State.Maintenance.AnyActive(r.Context()) {
		return false
	}
	ownerOf, err := s.State.Documents.SiteOwner(r.Context(), site)
	if err != nil {
		slog.ErrorContext(r.Context(), "site lookup failed", "error", err)
		writePublicError(w, r, http.StatusInternalServerError)
		return true
	}
	owner, own := ownerOf(path)
	if own || owner == nil {
		return false
	}
	lock := s.State.Maintenance.Active(r.Context(), owner.ID)
	if lock == nil || (s.State.MaintenanceBypass != nil && s.State.MaintenanceBypass(r, owner)) {
		return false
	}
	writeMaintenance(w, r, s.Themes, owner, lock)
	return true
}

// MaintenanceServer replaces the whole application during an update: every
// address answers with the maintenance page, only static files are served.
// lookup returns the website of a host and its lock, both optional.
func MaintenanceServer(config service.Config, themes *render.ThemeResolver, lookup func(host string) (*core.Site, *service.Maintenance)) http.Handler {
	files := &SiteRenderer{State: &service.AppState{Config: config}, Themes: themes}
	mux := chi.NewRouter()
	// The container is healthy, a load balancer keeps sending visitors.
	mux.Get("/healthz", healthz)
	mux.Get("/static/*", files.staticFiles)
	mux.HandleFunc("/*", func(w http.ResponseWriter, r *http.Request) {
		site, lock := lookup(requestHost(r))
		writeMaintenance(w, r, themes, site, lock)
	})
	return httpsec.Headers("SAMEORIGIN")(mux)
}

// SiteForHost finds a website by one of its domains.
func SiteForHost(sites []core.Site, host string) *core.Site {
	for i := range sites {
		for _, domain := range sites[i].Domains {
			if strings.EqualFold(core.DomainHost(domain), host) {
				return &sites[i]
			}
		}
	}
	for i := range sites {
		if sites[i].IsDefault {
			return &sites[i]
		}
	}
	return nil
}

func writeMaintenance(w http.ResponseWriter, r *http.Request, themes *render.ThemeResolver, site *core.Site, lock *service.Maintenance) {
	view := maintenanceViewFor(r, site, lock)
	wait := int64(maintenanceRefresh)
	if !view.Until.IsZero() {
		wait = max(wait, int64(min(time.Until(view.Until), maintenanceMaxWait).Seconds()))
	}
	header := w.Header()
	header.Set("Cache-Control", "no-store")
	header.Set("Retry-After", strconv.FormatInt(wait, 10))
	header.Set("X-Robots-Tag", "noindex")
	if r.URL.Path == "/search" || strings.Contains(r.Header.Get("Accept"), "application/json") {
		header.Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "maintenance", "message": view.Title}})
		return
	}
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Vary", "Accept-Language")
	html := maintenanceHTML(r, themes, site, view)
	w.WriteHeader(http.StatusServiceUnavailable)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(html))
	}
}

func maintenanceHTML(r *http.Request, themes *render.ThemeResolver, site *core.Site, view maintenanceView) string {
	if themes != nil {
		engine, err := themes.Engine(themeSiteKey(site))
		if err == nil {
			var html string
			if html, err = engine.Render(maintenanceTemplate, view); err == nil {
				return html
			}
		}
		if !errors.Is(err, render.ErrTemplateMissing) {
			slog.ErrorContext(r.Context(), "maintenance template failed", "error", err)
		}
	}
	var html strings.Builder
	if err := maintenancePage.Execute(&html, view); err != nil {
		slog.ErrorContext(r.Context(), "maintenance page failed", "error", err)
	}
	return html.String()
}

func maintenanceViewFor(r *http.Request, site *core.Site, lock *service.Maintenance) maintenanceView {
	view := maintenanceView{Refresh: maintenanceRefresh}
	own := map[string]service.MaintenanceText{}
	if lock != nil {
		for language, text := range lock.Texts {
			own[languageTag(language)] = text
		}
		if lock.Until != nil && time.Until(*lock.Until) > 0 {
			view.Until = lock.Until.UTC()
		}
	}
	// The address names the language first (/de/…), then the browser, then
	// the website.
	first, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	candidates := append([]string{languageTag(first)}, parseAcceptLanguages(r.Header.Get("Accept-Language"))...)
	if site != nil {
		view.SiteName = site.Name
		candidates = append(candidates, languageTag(site.DefaultLanguage), baseLanguage(site.DefaultLanguage))
	}
	view.Language = "en"
	for _, language := range candidates {
		_, custom := own[language]
		_, builtin := maintenanceTexts[language]
		if custom || builtin {
			view.Language = language
			break
		}
	}
	texts, ok := maintenanceTexts[baseLanguage(view.Language)]
	if !ok {
		texts = maintenanceTexts["en"]
	}
	view.Title, view.Text, view.EndText = texts.title, texts.text, texts.end
	custom := own[view.Language]
	if custom.Title != "" {
		view.Title = custom.Title
	}
	if custom.Text != "" {
		view.Text = custom.Text
	}
	if !view.Until.IsZero() {
		view.End = maintenanceEnd(view.Until, view.Language)
	}
	return view
}

func languageTag(code string) string {
	return strings.ToLower(strings.ReplaceAll(code, "_", "-"))
}

func baseLanguage(code string) string {
	base, _, _ := strings.Cut(languageTag(code), "-")
	return base
}

// maintenanceEnd shows UTC and lets the browser turn it into local time.
func maintenanceEnd(until time.Time, language string) template.HTML {
	//nolint:gosec // built from a time and a language code (letters, digits and "-") only
	return template.HTML(`<time id="maintenance-end" datetime="` + until.Format(time.RFC3339) + `">` + until.Format("2006-01-02 15:04") + ` UTC</time>` +
		`<script>(function(){var e=document.getElementById("maintenance-end");try{e.textContent=new Date(e.dateTime).toLocaleString("` + template.JSEscapeString(language) + `",{dateStyle:"long",timeStyle:"short"})}catch(_){}})()</script>`)
}
