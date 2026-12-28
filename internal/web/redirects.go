package web

// Redirect matching for the public router: exact
// matches beat regex matches, higher priority wins, then the older
// entry. Source types: "path" matches the request path, "uri" and
// "auto" match the whole request URI (path + query).

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"

	"log/slog"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// regexCache caches compiled redirect patterns (admin-controlled, so
// a small unbounded map is fine; entries are tiny).
var regexCache = struct {
	sync.Mutex
	entries map[string]*regexp.Regexp
}{entries: map[string]*regexp.Regexp{}}

func compileRedirectRegex(pattern string) *regexp.Regexp {
	regexCache.Lock()
	defer regexCache.Unlock()
	if compiled, ok := regexCache.entries[pattern]; ok {
		return compiled
	}
	compiled, err := regexp.Compile(pattern)
	if err != nil {
		return nil
	}
	regexCache.entries[pattern] = compiled
	return compiled
}

// resolveRedirect evaluates the active redirects of a site against
// the request and returns the winning entry (nil when nothing
// matches or the lookup fails — the router then falls through to
// normal document routing). Regex captures expand into the target
// ($1…$9).
func (s *SiteRenderer) resolveRedirect(r *http.Request, siteID *int64, requestPath string) *store.Redirect {
	if s.State.Redirects == nil {
		return nil
	}
	candidates, err := s.State.Redirects.Candidates(r.Context(), siteID)
	if err != nil {
		slog.ErrorContext(context.Background(), "redirect lookup failed", "error", err)
		return nil
	}
	requestURI := r.URL.RequestURI()
	var best *store.Redirect
	var expanded string
	bestScore := 0
	for index := range candidates {
		candidate := &candidates[index]
		score := matchScore(candidate, requestPath, requestURI)
		if score == 0 {
			continue
		}
		// Higher score first, then higher priority, then the older
		// entry (lower id).
		if best == nil || score > bestScore ||
			(score == bestScore && (candidate.Priority > best.Priority ||
				(candidate.Priority == best.Priority && candidate.ID < best.ID))) {
			chosen := *candidate
			expanded = candidate.Target
			if candidate.IsRegex {
				subject := requestPath
				if candidate.SourceType == "uri" || candidate.SourceType == "auto" {
					subject = requestURI
				}
				if pattern := compileRedirectRegex(candidate.Source); pattern != nil {
					expanded = expandRedirectTarget(pattern, candidate.Target, subject)
				}
			}
			best = &chosen
			bestScore = score
		}
	}
	if best != nil && expanded != best.Target {
		best.Target = expanded
	}
	return best
}

// expandRedirectTarget substitutes the regex captures of the match
// into the target ($1…$9).
func expandRedirectTarget(pattern *regexp.Regexp, target, subject string) string {
	indexes := pattern.FindStringSubmatchIndex(subject)
	if indexes == nil {
		return target
	}
	return string(pattern.ExpandString(nil, target, subject, indexes))
}

// matchScore reports how strongly a redirect candidate matches the
// request: 0 = no match, 1 = regex match, 2 = exact match.
func matchScore(candidate *store.Redirect, requestPath, requestURI string) int {
	subject := requestPath
	if candidate.SourceType == "uri" || candidate.SourceType == "auto" {
		subject = requestURI
	}
	if candidate.IsRegex {
		if compiled := compileRedirectRegex(candidate.Source); compiled != nil && compiled.MatchString(subject) {
			return 1
		}
		return 0
	}
	if candidate.Source == subject {
		return 2
	}
	return 0
}

// validRedirectTarget accepts local absolute paths and absolute
// http(s) URLs; anything else (scheme-less, protocol-relative,
// backslashes, control characters) is rejected so a manual row can
// never become an open redirect.
func validRedirectTarget(target string) bool {
	if target == "" || strings.Contains(target, "\\") {
		return false
	}
	// Every control character counts: browsers drop tabs and newlines
	// inside a URL, so "/\t/evil.example" becomes "//evil.example".
	for _, r := range target {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	if strings.HasPrefix(target, "/") {
		if strings.HasPrefix(target, "//") {
			return false
		}
		parsed, err := url.Parse(target)
		return err == nil && parsed.Scheme == "" && parsed.Host == ""
	}
	parsed, err := url.Parse(target)
	if err != nil {
		return false
	}
	return (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

// crossSiteRedirectTarget turns a local target into an absolute URL
// on the main domain of the target site (one scheme/domain source:
// the URL service); on lookup failure the unchanged target comes
// back (then it redirects within the current host instead).
func (s *SiteRenderer) crossSiteRedirectTarget(r *http.Request, targetSiteID int64, target string) string {
	if s.State.URLs != nil {
		if site, err := s.State.URLs.SiteOf(r.Context(), targetSiteID); err == nil && site != nil {
			// Scheme and domain follow the URL service (the site's
			// canonical identity), not the incoming request.
			return s.State.URLs.ForSite(site, target, true)
		}
		slog.WarnContext(r.Context(), "redirect target site lookup failed", "site_id", targetSiteID)
		return target
	}
	sites, err := s.State.Documents.ListSites(r.Context())
	if err != nil {
		slog.WarnContext(r.Context(), "redirect target site lookup failed", "site_id", targetSiteID)
		return target
	}
	for index := range sites {
		if sites[index].ID == targetSiteID && len(sites[index].Domains) > 0 {
			scheme := "http"
			if r.TLS != nil {
				scheme = "https"
			}
			return scheme + "://" + sites[index].Domains[0] + target
		}
	}
	slog.WarnContext(r.Context(), "redirect target site not found", "site_id", targetSiteID)
	return target
}

// targetSiteIDForPassthrough reports whether passthrough may render
// in place: only local paths of the same site (or without a target
// site) — cross-site passthrough would render in the wrong site
// context.
func targetSiteIDForPassthrough(redirect *store.Redirect, site *core.Site) bool {
	if redirect.TargetSiteID == nil {
		return true
	}
	return site != nil && *redirect.TargetSiteID == site.ID
}

// pageAt reports whether visitors find a page at an address of the site.
func (s *SiteRenderer) pageAt(ctx context.Context, site *core.Site, address string) (bool, error) {
	if site != nil && site.RootDocumentID != nil {
		rootPath, err := s.State.Documents.DocumentPath(ctx, *site.RootDocumentID)
		if err != nil {
			return false, err
		}
		address = strings.TrimSuffix(rootPath, "/") + address
	}
	document, err := s.State.Documents.GetPublishedByPath(ctx, address)
	return document != nil, err
}
