package service

// URLs is the one place that turns document ids and site-relative
// paths into URLs (ARCHITECTURE.md §Erweiterbarkeit): scheme and
// domain rules live here, so sitemap, redirects, canonical links,
// mail content and the path()/url() template functions all answer
// from the same source instead of each guessing.

import (
	"context"
	"fmt"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
)

// PathLookup resolves a document id to its current path.
type PathLookup func(ctx context.Context, documentID int64) (string, error)

// SiteIDLookup resolves the site a document belongs to (0 = none).
type SiteIDLookup func(ctx context.Context, documentID int64) (int64, error)

// SiteFetch loads a configured site by id.
type SiteFetch func(ctx context.Context, siteID int64) (*core.Site, error)

// URLService builds site-relative and absolute URLs.
type URLService struct {
	paths  PathLookup
	siteID SiteIDLookup
	sites  SiteFetch
	scheme string
}

// NewURLService builds the service; the public scheme serves
// non-request contexts (sitemap, mail) and defaults to "https".
func NewURLService(paths PathLookup, siteID SiteIDLookup, sites SiteFetch) *URLService {
	return &URLService{paths: paths, siteID: siteID, sites: sites, scheme: "https"}
}

// SetScheme overrides the public scheme (env TONKAGO_PUBLIC_SCHEME).
func (s *URLService) SetScheme(scheme string) {
	scheme = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(scheme)), "://")
	if scheme == "http" || scheme == "https" {
		s.scheme = scheme
	}
}

// Path resolves the current path of a document id ("" for id <= 0).
func (s *URLService) Path(ctx context.Context, documentID int64) (string, error) {
	if documentID <= 0 || s.paths == nil {
		return "", nil
	}
	return s.paths(ctx, documentID)
}

// ForSite builds the URL of a site-relative path: relative, or
// absolute on the main domain of the site. Without a site or domain
// the path passes through unchanged.
func (s *URLService) ForSite(site *core.Site, path string, absolute bool) string {
	if !absolute || site == nil || len(site.Domains) == 0 || site.Domains[0] == "" {
		return path
	}
	domain := strings.SplitN(site.Domains[0], ":", 2)[0]
	return fmt.Sprintf("%s://%s%s", s.scheme, domain, path)
}

// Base is the address of the main domain of a site without a path,
// with its port when the domain names one ("" without a domain).
func (s *URLService) Base(site *core.Site) string {
	if site == nil || len(site.Domains) == 0 || site.Domains[0] == "" {
		return ""
	}
	return s.scheme + "://" + site.Domains[0]
}

// SiteOf loads a configured site by id (nil when unknown).
func (s *URLService) SiteOf(ctx context.Context, siteID int64) (*core.Site, error) {
	if s.sites == nil {
		return nil, core.ErrNotFound
	}
	return s.sites(ctx, siteID)
}

// Document resolves the URL of a document id: its current path on
// the site it belongs to (relative or absolute). Unknown ids answer
// "" — callers render nothing instead of broken links.
func (s *URLService) Document(ctx context.Context, documentID int64, absolute bool) (string, error) {
	path, err := s.Path(ctx, documentID)
	if err != nil || path == "" {
		return "", err
	}
	if absolute && s.siteID != nil && s.sites != nil {
		if siteID, err := s.siteID(ctx, documentID); err == nil && siteID > 0 {
			if site, err := s.sites(ctx, siteID); err == nil {
				return s.ForSite(site, path, true), nil
			}
		}
	}
	return path, nil
}
