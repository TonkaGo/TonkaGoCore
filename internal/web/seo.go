package web

// SEO output of public pages: the data behind {{ .Doc.SeoHead }} and
// robots.txt.

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
)

// configureSeo hands the document's search/sharing data and the bundle
// head contributions to the view ({{ .Doc.SeoHead }}).
func (s *SiteRenderer) configureSeo(r *http.Request, view *render.DocumentView, document *core.Document, site *core.Site, siteName string) {
	title := document.SeoTitle
	if title == "" {
		title = document.NavName
	}
	info := render.SeoInfo{
		Title: title, Description: document.SeoDescription, Canonical: document.SeoCanonical,
		Robots: document.SeoRobots, SiteName: siteName, Language: document.Language,
	}
	if s.State.URLs != nil {
		if site != nil && site.ID > 0 && site.ID == document.SiteID && document.ID > 0 && document.Path != "" {
			info.URL = s.State.URLs.ForSite(site, document.Path, true)
		} else if absolute, err := s.State.URLs.Document(r.Context(), document.ID, true); err == nil {
			info.URL = absolute
		}
		if document.OgImageAssetID != nil {
			info.ImageURL = s.State.URLs.ForSite(site, publicAssetURL(strconv.FormatInt(*document.OgImageAssetID, 10), ""), true)
		}
	}
	// Canonical, og:url and og:image must be absolute. Without a site domain
	// the URL service answers relative paths; the Host header is no
	// substitute (static pages are cached), so those tags stay out.
	if !strings.HasPrefix(info.URL, "http") {
		info.URL = ""
	}
	if !strings.HasPrefix(info.ImageURL, "http") {
		info.ImageURL = ""
	}
	info.Page = core.HeadPage{DocumentID: document.ID, Path: document.Path, URL: info.URL, Language: document.Language, SiteKey: themeSiteKey(site)}
	view.SetSeo(info)
	view.SetHeadContributors(s.State.HeadContributors)
}

// defaultRobots is the robots.txt of a site without its own: crawl
// everything except the admin area and point to the sitemap.
func defaultRobots(base string) string {
	return "User-agent: *\nDisallow: /admin\n\nSitemap: " + base + "/sitemap.xml\n"
}

// robots serves /robots.txt: the website setting "robots_txt" (per site
// or global) when set, else the default.
func (s *SiteRenderer) robots(w http.ResponseWriter, r *http.Request) {
	site, err := s.resolveSite(r)
	if err == nil && site == nil {
		site, err = s.State.Documents.DefaultSite(r.Context())
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	base := ""
	if s.State.URLs != nil && site != nil {
		base = strings.TrimSuffix(s.State.URLs.ForSite(site, "/", true), "/")
	}
	if base == "" || strings.HasSuffix(base, "//") {
		scheme := "https"
		if r.TLS == nil {
			scheme = "http"
		}
		base = scheme + "://" + r.Host
	}
	body := defaultRobots(base)
	if s.State.WebsiteSettings != nil {
		var siteID *int64
		if site != nil {
			siteID = &site.ID
		}
		if row, err := s.State.WebsiteSettings.FindForRender(r.Context(), siteID, "robots_txt"); err == nil && row != nil && strings.TrimSpace(row.Value) != "" {
			body = strings.TrimSpace(row.Value) + "\n"
			// A custom text still points to the sitemap unless it names one.
			if !strings.Contains(strings.ToLower(body), "sitemap:") {
				body += "\nSitemap: " + base + "/sitemap.xml\n"
			}
		}
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(body))
}
