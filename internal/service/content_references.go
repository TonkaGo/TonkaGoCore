package service

import (
	"context"
	"fmt"
	"net"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
)

// ReferenceResolver resolves internal references as seen from the
// current site: a document reference becomes the target's current URL
// (its path, or the main domain of another site), an asset reference
// its public URL. Unpublished or unlinkable targets do not resolve.
func (s *DocumentService) ReferenceResolver(ctx context.Context, current *core.Site) core.ReferenceResolver {
	return func(kind string, id int64) (string, bool) {
		switch kind {
		case core.RefAsset:
			return fmt.Sprintf("/asset/%d", id), true
		case core.RefDocument:
			target, err := s.documents.Get(ctx, id)
			if err != nil || target == nil || !target.Published {
				return "", false
			}
			switch target.Type {
			case core.DocumentTypeLink:
				url, err := s.LinkTargetForSite(ctx, target, current)
				return url, err == nil && url != ""
			case core.DocumentTypeDocument:
				url, err := s.documentURLForSite(ctx, target.Path, current)
				return url, err == nil
			}
		}
		return "", false
	}
}

// MailReferenceResolver resolves links for outgoing mail. A page or link
// document resolves to its absolute URL on the domain its own site defines
// (a subpage of a site with domains is linked on that domain); a site
// without domains falls back to the domain of the sending page's site.
// Assets are linked on the sending site's domain.
func (s *DocumentService) MailReferenceResolver(ctx context.Context, sender *core.Site) core.ReferenceResolver {
	resolve := s.ReferenceResolver(ctx, nil)
	return func(kind string, id int64) (string, bool) {
		url, ok := resolve(kind, id)
		if !ok {
			return "", false
		}
		if strings.HasPrefix(url, "/") {
			return absoluteURL(sender, url), true
		}
		return url, true
	}
}

// absoluteURL prefixes a site-relative path with the main domain of the
// site (https; http for localhost and loopback addresses, as the page
// links do). Without a domain the path stays relative.
func absoluteURL(site *core.Site, path string) string {
	if site == nil || len(site.Domains) == 0 || !strings.HasPrefix(path, "/") {
		return path
	}
	host := site.Domains[0]
	scheme := "https://"
	if ip := net.ParseIP(host); host == "localhost" || (ip != nil && ip.IsLoopback()) {
		scheme = "http://"
	}
	return scheme + host + path
}

// sourceSite is the site a document is served from (nil when none).
func (s *DocumentService) sourceSite(ctx context.Context, documentID int64) (*core.Site, error) {
	document, err := s.documents.Get(ctx, documentID)
	if err != nil || document == nil {
		return nil, err
	}
	site, _, err := s.siteForPath(ctx, document.Path)
	return site, err
}

// normalizeReferences prepares the editables of a document for storage:
// links are stored canonical and rich-text hrefs resolved for the
// document's site. It rewrites the slice in place.
func (s *DocumentService) normalizeReferences(ctx context.Context, documentID int64, editables []core.DocumentEditable) error {
	site, err := s.sourceSite(ctx, documentID)
	if err != nil {
		return err
	}
	out, _, err := core.NormalizeEditables(editables, s.ReferenceResolver(ctx, site))
	if err != nil {
		return err
	}
	copy(editables, out)
	return nil
}

// RefreshReferences re-resolves the stored links that point at the given
// documents. Every source (live and draft content) is rewritten when its
// resolved hrefs changed, which re-indexes it. Returns the number of
// rewritten sources.
func (s *DocumentService) RefreshReferences(ctx context.Context, targetIDs ...int64) (int, error) {
	type sourceKey struct {
		documentID int64
		scope      string
	}
	seen := make(map[sourceKey]bool)
	var sources []sourceKey
	for _, target := range targetIDs {
		rows, err := s.documents.ContentReferenceSources(ctx, core.RefDocument, target)
		if err != nil {
			return 0, err
		}
		for _, row := range rows {
			key := sourceKey{documentID: row.DocumentID, scope: row.Scope}
			if !seen[key] {
				seen[key] = true
				sources = append(sources, key)
			}
		}
	}
	rewritten := 0
	for _, source := range sources {
		changed, err := s.rewriteReferences(ctx, source.documentID, source.scope, false)
		if err != nil {
			return rewritten, err
		}
		if changed {
			rewritten++
		}
	}
	return rewritten, nil
}

// RefreshReferencesSubtree refreshes the links to a document and to every
// document below it: a moved or renamed subtree changes all their URLs.
func (s *DocumentService) RefreshReferencesSubtree(ctx context.Context, rootID int64) (int, error) {
	subtree, err := s.documents.Subtree(ctx, rootID)
	if err != nil {
		return 0, err
	}
	ids := []int64{rootID}
	for _, document := range subtree {
		if document.ID != rootID {
			ids = append(ids, document.ID)
		}
	}
	return s.RefreshReferences(ctx, ids...)
}

// MigrateReferences rewrites the stored content of every document (live
// and draft) into the canonical reference form with current hrefs and
// re-indexes it. Run once after the reference format change; the
// rewrite always runs so content stored before the index existed is
// indexed too. Returns the number of documents whose values changed.
func (s *DocumentService) MigrateReferences(ctx context.Context) (int, error) {
	ids, err := s.documents.ListAllDocumentIDs(ctx)
	if err != nil {
		return 0, err
	}
	changed := 0
	for _, id := range ids {
		for _, scope := range []string{"live", "draft"} {
			didChange, err := s.rewriteReferences(ctx, id, scope, true)
			if err != nil {
				return changed, fmt.Errorf("document %d (%s): %w", id, scope, err)
			}
			if didChange {
				changed++
			}
		}
	}
	return changed, nil
}

// rewriteReferences normalizes one scope of a document and saves it when
// something changed; force saves even without changes (re-index).
func (s *DocumentService) rewriteReferences(ctx context.Context, documentID int64, scope string, force bool) (bool, error) {
	site, err := s.sourceSite(ctx, documentID)
	if err != nil {
		return false, err
	}
	resolve := s.ReferenceResolver(ctx, site)
	live := scope == "live"
	var editables []core.DocumentEditable
	if live {
		editables, err = s.documents.ListEditablesLive(ctx, documentID)
	} else {
		editables, err = s.documents.ListEditablesDraft(ctx, documentID)
	}
	if err != nil {
		return false, err
	}
	if len(editables) == 0 {
		return false, nil
	}
	out, changed, err := core.NormalizeEditables(editables, resolve)
	if err != nil {
		return false, err
	}
	if !changed && !force {
		return false, nil
	}
	if live {
		err = s.documents.ReplaceEditablesLive(ctx, documentID, out)
	} else {
		err = s.documents.SaveEditablesDraft(ctx, documentID, out)
	}
	return changed, err
}
