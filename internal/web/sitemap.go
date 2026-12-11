package web

// Site extras (editor-style): sitemap.xml for the public site search
// engines (published documents of the resolved site) — the redirects
// live in the project theme's error handling for now.

import (
	"encoding/xml"
	"log/slog"
	"net/http"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
)

// sitemapURL is one <url> entry of the sitemap.
type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

// sitemapDocument is the sitemap.xml root.
type sitemapDocument struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

// sitemap renders the published document tree of the site as sitemap
// XML (host-based site resolution like the page delivery).
func (s *SiteRenderer) sitemap(w http.ResponseWriter, r *http.Request) {
	site, err := s.resolveSite(r)
	if err != nil {
		slog.ErrorContext(r.Context(), "site lookup failed", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if site == nil {
		site, err = s.State.Documents.DefaultSite(r.Context())
		if err != nil {
			slog.ErrorContext(r.Context(), "default site lookup failed", "error", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
	}
	if site == nil || site.RootDocumentID == nil {
		http.NotFound(w, r)
		return
	}
	rootPath, err := s.State.Documents.DocumentPath(r.Context(), *site.RootDocumentID)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	// Walk the published tree from the site root; the start page
	// itself leads the list (Loc "/").
	// The canonical host is the site's main domain, not the request's
	// Host header (cache poisoning with attacker hosts).
	baseHost := r.Host
	if len(site.Domains) > 0 && site.Domains[0] != "" {
		baseHost = site.Domains[0]
	}
	urls := []sitemapURL{}
	root, err := s.State.Documents.Get(r.Context(), core.UserAccess{IsAdmin: true}, *site.RootDocumentID)
	if err == nil && root != nil && root.Published {
		urls = append(urls, sitemapURL{
			Loc:     "https://" + baseHost + "/",
			LastMod: root.UpdatedAt.Format("2006-01-02"),
		})
	}
	var walk func(parentID int64, basePath string) error
	walk = func(parentID int64, basePath string) error {
		children, err := s.State.Documents.ListChildren(r.Context(), core.UserAccess{IsAdmin: true}, parentID)
		if err != nil {
			return err
		}
		for _, document := range children {
			if !document.Published || document.Type == "link" || document.Type == core.DocumentTypeEmail {
				continue
			}
			// The site's error document does not belong in a sitemap.
			if site.ErrorDocumentID != nil && document.ID == *site.ErrorDocumentID {
				continue
			}
			// Folders are no pages: walk their children, no URL entry.
			if document.Type != core.DocumentTypeFolder {
				relative := document.Path
				if rootPath != "/" {
					relative = strings.TrimPrefix(document.Path, strings.TrimSuffix(rootPath, "/"))
				}
				urls = append(urls, sitemapURL{
					Loc:     "https://" + baseHost + relative,
					LastMod: document.UpdatedAt.Format("2006-01-02"),
				})
			}
			if err := walk(document.ID, document.Path); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(*site.RootDocumentID, rootPath); err != nil {
		slog.ErrorContext(r.Context(), "sitemap failed", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	document := sitemapDocument{Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9", URLs: urls}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	encoder := xml.NewEncoder(w)
	encoder.Indent("", "  ")
	_ = encoder.Encode(document)
}
