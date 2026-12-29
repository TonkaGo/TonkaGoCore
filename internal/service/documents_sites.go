package service

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/events"
)

// siteRoot is a website with the path of its start page ("/" for the top page).
type siteRoot struct {
	site *core.Site
	path string
}

func (s *DocumentService) siteRoots(ctx context.Context) ([]siteRoot, error) {
	sites, err := s.documents.ListSites(ctx)
	if err != nil {
		return nil, fmt.Errorf("list sites for link target: %w", err)
	}
	roots := make([]siteRoot, 0, len(sites))
	for i := range sites {
		if sites[i].RootDocumentID == nil {
			continue
		}
		root, err := s.documents.Get(ctx, *sites[i].RootDocumentID)
		if err != nil {
			return nil, fmt.Errorf("load site root for link target: %w", err)
		}
		if root == nil {
			continue
		}
		path := strings.TrimSuffix(root.Path, "/")
		if path == "" {
			path = "/"
		}
		roots = append(roots, siteRoot{site: &sites[i], path: path})
	}
	return roots, nil
}

// closestSite picks the longest start page above the path. A "/" root
// only matches the top page itself.
func closestSite(roots []siteRoot, path string) (*core.Site, string) {
	var selected *core.Site
	rootPath := ""
	for _, root := range roots {
		if (path == root.path || strings.HasPrefix(path, root.path+"/")) && len(root.path) > len(rootPath) {
			selected, rootPath = root.site, root.path
		}
	}
	return selected, rootPath
}

// siteForPath returns the site whose root is the longest match for the
// path (nil when no site root matches) and that root's path.
func (s *DocumentService) siteForPath(ctx context.Context, path string) (*core.Site, string, error) {
	roots, err := s.siteRoots(ctx)
	if err != nil {
		return nil, "", err
	}
	site, rootPath := closestSite(roots, path)
	return site, rootPath, nil
}

// SiteOwner returns a check that names the website a path is shown on
// (nil when no start page lies above it) and tells whether visitors of the
// current website find it there. A "/" start page owns every path without a
// closer one. Websites with the same start page share their pages.
func (s *DocumentService) SiteOwner(ctx context.Context, current *core.Site) (func(path string) (owner *core.Site, own bool), error) {
	roots, err := s.siteRoots(ctx)
	if err != nil {
		return nil, err
	}
	var top *core.Site
	for _, root := range roots {
		if root.path == "/" {
			top = root.site
		}
	}
	return func(path string) (*core.Site, bool) {
		owner, _ := closestSite(roots, path)
		if owner == nil {
			owner = top
		}
		if owner == nil || current == nil || current.RootDocumentID == nil {
			return owner, owner == nil && (current == nil || current.RootDocumentID == nil)
		}
		return owner, owner.ID == current.ID || *owner.RootDocumentID == *current.RootDocumentID
	}, nil
}

// SiteOfDocument returns the website a document is shown on: the one with
// the closest start page above it. Pages of a nested website keep the stored
// site of their parent, which only counts when no start page matches.
func (s *DocumentService) SiteOfDocument(ctx context.Context, document *core.Document) (*core.Site, error) {
	site, _, _, err := s.AddressOf(ctx, document)
	return site, err
}

// AddressOf returns the website of a document and its address there, without
// the path of the start page. Visitors cannot reach documents outside the
// start page of their website; these keep their path as address.
func (s *DocumentService) AddressOf(ctx context.Context, document *core.Document) (site *core.Site, address string, reachable bool, err error) {
	site, rootPath, err := s.siteForPath(ctx, document.Path)
	if err != nil {
		return nil, "", false, err
	}
	if site == nil {
		if document.SiteID > 0 {
			site, err = s.documents.GetSite(ctx, document.SiteID)
		}
		return site, document.Path, err == nil && (site == nil || site.RootDocumentID == nil), err
	}
	return site, siteAddress(document.Path, rootPath), true, nil
}

// siteAddress removes the path of the start page.
func siteAddress(path, rootPath string) string {
	if rootPath != "/" {
		path = strings.TrimPrefix(path, rootPath)
	}
	if path == "" {
		return "/"
	}
	return path
}

func (s *DocumentService) documentURLForSite(ctx context.Context, path string, current *core.Site) (string, error) {
	selected, rootPath, err := s.siteForPath(ctx, path)
	if err != nil {
		return "", err
	}
	if selected == nil {
		return path, nil
	}
	relative := siteAddress(path, rootPath)
	if current != nil && current.ID == selected.ID || len(selected.Domains) == 0 {
		return relative, nil
	}
	scheme := "https://"
	if isLoopbackDomain(selected.Domains[0]) {
		scheme = "http://"
	}
	return scheme + selected.Domains[0] + relative, nil
}

// SiteRoot stores the editor-style site definition: root document
// (Startseite), domains and the 404 page. Requires settings.manage.
func (s *DocumentService) UpdateSiteRoot(ctx context.Context, access core.UserAccess, siteID int64, rootDocumentID *int64, domains []string, errorDocumentID *int64) (core.Site, error) {
	return s.UpdateSite(ctx, access, siteID, SiteUpdate{
		RootDocumentID:  rootDocumentID,
		Domains:         &domains,
		ErrorDocumentID: errorDocumentID,
	})
}

// SiteUpdate carries one site update (nil pointers keep the values).
type SiteUpdate struct {
	RootDocumentID         *int64
	ClearRootDocument      bool
	Domains                *[]string
	ErrorDocumentID        *int64
	ClearErrorDocument     bool
	RedirectToMainDomain   *bool
	ErrorDocuments         map[string]int64
	IsDefault              *bool
	RedirectUnknownDomains *bool
	// MailFrom is the default sender of the site ("" clears it).
	MailFrom    *string
	MailProfile *string
}

// isLoopbackDomain reports a local domain, which is served over http.
func isLoopbackDomain(domain string) bool {
	host := core.DomainHost(domain)
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

const siteDomainPattern = `^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)*$`

func normalizeSiteDomains(domains []string) ([]string, error) {
	result := make([]string, 0, len(domains))
	seen := make(map[string]bool)
	pattern, err := regexp.Compile(siteDomainPattern)
	if err != nil {
		return nil, fmt.Errorf("compile domain validation: %w", err)
	}
	for _, value := range domains {
		domain := strings.ToLower(strings.TrimSpace(value))
		// A port is allowed for links (localhost:8080); requests match
		// by host name only.
		host := core.DomainHost(domain)
		if port, found := strings.CutPrefix(domain, host+":"); found {
			if number, err := strconv.Atoi(port); err != nil || number < 1 || number > 65535 {
				return nil, fmt.Errorf("%w: invalid port in %q", core.ErrInvalid, value)
			}
		}
		if len(host) > 253 || (net.ParseIP(host) == nil && !pattern.MatchString(host)) {
			return nil, fmt.Errorf("%w: invalid domain %q (without protocol)", core.ErrInvalid, value)
		}
		if seen[host] {
			return nil, fmt.Errorf("%w: Domain %q specified more than once", core.ErrInvalid, host)
		}
		seen[host] = true
		result = append(result, domain)
	}
	return result, nil
}

func (s *DocumentService) CreateSite(ctx context.Context, access core.UserAccess, rootID int64, update SiteUpdate) (core.Site, error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.Site{}, fmt.Errorf("%w: settings.manage is missing", core.ErrForbidden)
	}
	document, err := s.Get(ctx, access, rootID)
	if err != nil {
		return core.Site{}, err
	}
	if document == nil {
		return core.Site{}, core.ErrNotFound
	}
	if document.Type != core.DocumentTypeDocument {
		return core.Site{}, fmt.Errorf("%w: only pages can be home pages", core.ErrInvalid)
	}
	site := core.Site{Key: fmt.Sprintf("site-%d", rootID), Name: document.Key, DefaultLanguage: document.Language, RootDocumentID: &rootID, Domains: []string{}, ErrorDocuments: map[string]int64{}}
	if err := applySiteUpdate(&site, update); err != nil {
		return core.Site{}, err
	}
	site.RootDocumentID = &rootID
	result, err := s.documents.CreateSite(ctx, site)
	if err == nil {
		s.emitEvent(events.Event{Type: events.TypeDocumentMoved, Kind: events.KindDocument, ID: rootID})
	}
	return result, err
}

// UpdateSite stores the site configuration (settings.manage); fields
// not present in the update keep their value (ErrorDocuments replaces
// the whole map when non-nil).
func (s *DocumentService) UpdateSite(ctx context.Context, access core.UserAccess, siteID int64, update SiteUpdate) (core.Site, error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return core.Site{}, fmt.Errorf("%w: settings.manage is missing", core.ErrForbidden)
	}
	site, err := s.documents.GetSite(ctx, siteID)
	if err != nil {
		return core.Site{}, err
	}
	if site == nil {
		return core.Site{}, core.ErrNotFound
	}
	// The topmost home (path "/" of the effective default site) is
	// protected: its home status cannot be removed via the API.
	if update.ClearRootDocument && site.RootDocumentID != nil {
		if def, err := s.DefaultSite(ctx); err == nil && def != nil && def.ID == site.ID && site.IsDefault {
			if root, err := s.documents.Get(ctx, *site.RootDocumentID); err == nil && root != nil && root.Path == "/" {
				return core.Site{}, core.NewCodedConflict("root_remove_forbidden", "The top-level home page cannot be removed")
			}
		}
	}
	if update.RootDocumentID != nil {
		document, err := s.Get(ctx, access, *update.RootDocumentID)
		if err != nil {
			return core.Site{}, err
		}
		if document == nil {
			return core.Site{}, core.ErrNotFound
		}
		if document.Type != core.DocumentTypeDocument {
			return core.Site{}, fmt.Errorf("%w: only pages can be home pages", core.ErrInvalid)
		}
	}
	if err := applySiteUpdate(site, update); err != nil {
		return core.Site{}, err
	}
	result, err := s.documents.UpdateSite(ctx, *site)
	if err == nil && site.RootDocumentID != nil {
		s.emitEvent(events.Event{Type: events.TypeDocumentMoved, Kind: events.KindDocument, ID: *site.RootDocumentID})
	}
	return result, err
}

func applySiteUpdate(site *core.Site, update SiteUpdate) error {
	if update.RootDocumentID != nil {
		site.RootDocumentID = update.RootDocumentID
	} else if update.ClearRootDocument {
		site.RootDocumentID = nil
	}
	if update.Domains != nil {
		domains, err := normalizeSiteDomains(*update.Domains)
		if err != nil {
			return err
		}
		site.Domains = domains
	}
	if update.ErrorDocumentID != nil {
		site.ErrorDocumentID = update.ErrorDocumentID
	} else if update.ClearErrorDocument {
		site.ErrorDocumentID = nil
	}
	if update.RedirectToMainDomain != nil {
		site.RedirectToMainDomain = *update.RedirectToMainDomain
	}
	if update.RedirectUnknownDomains != nil {
		site.RedirectUnknownDomains = *update.RedirectUnknownDomains
	}
	if update.MailProfile != nil {
		site.MailProfile = *update.MailProfile
	}
	if update.MailFrom != nil {
		from := strings.TrimSpace(*update.MailFrom)
		if from != "" && !validMailbox(from) {
			return &ValidationError{Message: "Invalid sender address.", Fields: map[string][]string{"mail_from": {"invalid"}}}
		}
		site.MailFrom = from
	}
	if update.ErrorDocuments != nil {
		site.ErrorDocuments = update.ErrorDocuments
	}
	if update.IsDefault != nil {
		site.IsDefault = *update.IsDefault
	}
	return nil
}

// DefaultSite selects the explicit default or the first home in tree order.
func (s *DocumentService) DefaultSite(ctx context.Context) (*core.Site, error) {
	sites, err := s.documents.ListSites(ctx)
	if err != nil {
		return nil, err
	}
	byRoot := make(map[int64]*core.Site, len(sites))
	for i := range sites {
		if sites[i].RootDocumentID == nil {
			continue
		}
		if sites[i].IsDefault {
			return &sites[i], nil
		}
		byRoot[*sites[i].RootDocumentID] = &sites[i]
	}
	if len(byRoot) == 0 {
		return nil, nil
	}
	roots, err := s.documents.ListRoots(ctx)
	if err != nil {
		return nil, err
	}
	var visit func([]core.Document) (*core.Site, error)
	visit = func(documents []core.Document) (*core.Site, error) {
		for _, document := range documents {
			if site := byRoot[document.ID]; site != nil {
				return site, nil
			}
			children, err := s.documents.ListChildren(ctx, document.ID)
			if err != nil {
				return nil, err
			}
			if site, err := visit(children); site != nil || err != nil {
				return site, err
			}
		}
		return nil, nil
	}
	return visit(roots)
}

// FindSiteByHost resolves a request host against the site domains.
func (s *DocumentService) FindSiteByHost(ctx context.Context, host string) (*core.Site, error) {
	return s.documents.FindSiteByDomain(ctx, host)
}

// SiteKey returns the theme key of a site ("" for id 0) for per-site
// template resolution in previews and mail rendering.
func (s *DocumentService) SiteKey(ctx context.Context, id int64) (string, error) {
	if id <= 0 {
		return "", nil
	}
	site, err := s.documents.GetSite(ctx, id)
	if err != nil || site == nil {
		return "", err
	}
	return site.Key, nil
}

// validateControllerKey enforces document-level controller
// selection: pages only, and the key must be registered for the
// document's site + template.
func (s *DocumentService) validateControllerKey(ctx context.Context, siteID int64, docType, key string) error {
	if key == "" {
		return nil
	}
	if docType != core.DocumentTypeDocument && docType != core.DocumentTypeEmail {
		return fmt.Errorf("%w: Template controller only for pages and emails", core.ErrInvalid)
	}
	if s.controllerKeys == nil {
		return fmt.Errorf("%w: unknown template controller %q", core.ErrInvalid, key)
	}
	site, err := s.documents.GetSite(ctx, siteID)
	if err != nil || site == nil || !s.controllerKeys.HasControllerKey(site.Key, key) {
		return fmt.Errorf("%w: unknown template controller %q", core.ErrInvalid, key)
	}
	return nil
}

// MarkStaticGenerated stamps the static generation time of a document.
func (s *DocumentService) MarkStaticGenerated(ctx context.Context, id int64) error {
	return s.documents.MarkStaticGenerated(ctx, id, time.Now().UTC())
}

// ClearStaticGenerated drops the static generation stamp so the next
// public request regenerates the static rendering.
func (s *DocumentService) ClearStaticGenerated(ctx context.Context, id int64) error {
	return s.documents.ClearStaticGenerated(ctx, id)
}

// CheckRestoreSite compares the current website with the boundary recorded
// at deletion. Older snapshots only carry the stored document site.
func (s *DocumentService) CheckRestoreSite(ctx context.Context, doc core.Document, boundaryID *int64) error {
	roots, err := s.documents.DocumentSitePaths(ctx)
	if err != nil {
		return err
	}
	policy := core.SitePolicy{Roots: roots}
	current := policy.Match(doc.Path).ID
	if (boundaryID != nil && current != *boundaryID) || (boundaryID == nil && current != 0 && current != doc.SiteID) {
		return core.ErrConflict
	}
	return nil
}

// DocumentSiteResolver snapshots site roots once per listing. Call it only
// on visible documents. A new nested site can retain its parent's stored ID.
func (s *DocumentService) DocumentSiteResolver(ctx context.Context) (func(core.Document) string, error) {
	sites, err := s.documents.DocumentSitePaths(ctx)
	if err != nil {
		return nil, err
	}
	keys := make(map[int64]string, len(sites))
	roots := make(map[string]string, len(sites))
	for _, site := range sites {
		keys[site.ID] = site.Key
		if site.Path != "" {
			path := strings.TrimSuffix(site.Path, "/")
			if _, exists := roots[path]; !exists {
				roots[path] = site.Key
			}
		}
	}
	return func(doc core.Document) string {
		// Walk path segments, most specific first. A root at / maps to "".
		path := doc.Path
		for {
			if key, ok := roots[path]; ok {
				return key
			}
			end := strings.LastIndexByte(path, '/')
			if end < 0 {
				return keys[doc.SiteID]
			}
			path = path[:end]
		}
	}, nil
}
