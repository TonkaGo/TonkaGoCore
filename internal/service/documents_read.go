package service

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// ListSites returns the configured sites (multi-site).
func (s *DocumentService) ListSites(ctx context.Context) ([]core.Site, error) {
	return s.documents.ListSites(ctx)
}

// DocumentGrid is one page of the studio document grid with
// pagination metadata.
type DocumentGrid struct {
	Items   []core.Document
	Page    int
	PerPage int
	Total   int64
	Pages   int
}

// Grid returns the studio document grid: all documents (recursively),
// search and type filter, ordered by path, paginated. Rows outside
// the caller's view rights are dropped before pagination. Requires
// can_list at the root.
func (s *DocumentService) Grid(ctx context.Context, access core.UserAccess, term, typeFilter string, page, perPage int) (DocumentGrid, error) {
	if err := requireRight(access, core.ElementDocument, "/", core.RightList); err != nil {
		return DocumentGrid{}, err
	}
	if perPage < 1 {
		perPage = 25
	}
	if perPage > 100 {
		perPage = 100
	}
	if page < 1 {
		page = 1
	}
	// Stream the matches in bounded batches: rights filtering and
	// pagination stay in Go (grants are path-prefix based), but at
	// most one batch plus the requested page sits in memory.
	const batchSize = 500
	start := (page - 1) * perPage
	items := []core.Document{}
	total := 0
	for offset := int32(0); ; offset += batchSize {
		matched, err := s.documents.SearchGrid(ctx, term, typeFilter, batchSize, offset)
		if err != nil {
			return DocumentGrid{}, err
		}
		if len(matched) == 0 {
			break
		}
		for _, item := range matched {
			if !access.Allows(core.ElementDocument, item.Path, core.RightView) {
				continue
			}
			if total >= start && len(items) < perPage {
				items = append(items, item)
			}
			total++
		}
		if len(matched) < batchSize {
			break
		}
	}
	pages := total / perPage
	if total%perPage > 0 {
		pages++
	}
	return DocumentGrid{Items: items, Page: page, PerPage: perPage, Total: int64(total), Pages: pages}, nil
}

// EachVisible streams every document the caller may view, ordered by
// path, in bounded batches (search term and type filter as in Grid).
// fn returns false to stop early. Used by the bundle host listing.
func (s *DocumentService) EachVisible(ctx context.Context, access core.UserAccess, filter core.DocumentScan, fn func(core.Document) bool) error {
	const batchSize = 500
	after := ""
	for {
		matched, err := s.documents.DocumentBatch(ctx, filter, after, batchSize)
		if err != nil {
			return err
		}
		for _, item := range matched {
			if err := ctx.Err(); err != nil {
				return err
			}
			after = item.Path
			if !access.Allows(core.ElementDocument, item.Path, core.RightView) {
				continue
			}
			if !fn(item) {
				return nil
			}
		}
		if len(matched) < batchSize {
			return nil
		}
	}
}

// ListRoots returns the root documents.
func (s *DocumentService) ListRoots(ctx context.Context, access core.UserAccess) ([]core.Document, error) {
	if access.Sites != nil && !access.IsAdmin {
		// A site can start below an invisible parent. Expose only the
		// listable roots, never synthetic rights on the parent.
		var visible []core.Document
		if access.Allows(core.ElementDocument, "/", core.RightList) {
			roots, err := s.documents.ListRoots(ctx)
			if err != nil {
				return nil, err
			}
			visible = listableOnly(access, core.ElementDocument, roots, func(d core.Document) string { return d.Path })
		}
		for _, root := range access.Sites.Roots {
			if !access.Allows(core.ElementDocument, root.Path, core.RightList) {
				continue
			}
			already := false
			for _, d := range visible {
				if d.Path == root.Path {
					already = true
					break
				}
			}
			if already {
				continue
			}
			doc, err := s.documents.GetByPath(ctx, root.Path)
			if err != nil {
				return nil, err
			}
			if doc == nil {
				continue
			}
			if doc.ParentID != nil {
				parent, err := s.documents.Get(ctx, *doc.ParentID)
				if err != nil {
					return nil, err
				}
				if parent != nil && access.Allows(core.ElementDocument, parent.Path, core.RightList) {
					continue
				}
			}
			visible = append(visible, *doc)
		}
		return visible, nil
	}
	if err := requireRight(access, core.ElementDocument, "/", core.RightList); err != nil {
		return nil, err
	}
	roots, err := s.documents.ListRoots(ctx)
	if err != nil {
		return nil, err
	}
	return listableOnly(access, core.ElementDocument, roots, func(d core.Document) string { return d.Path }), nil
}

// ListChildren returns the children of a node.
// GetByPath resolves one document by its path (template helper
// lookup); missing paths read as (nil, nil) like other lookups.
func (s *DocumentService) GetByPath(ctx context.Context, access core.UserAccess, path string) (*core.Document, error) {
	document, err := s.documents.GetByPath(ctx, path)
	if err != nil {
		return nil, err
	}
	if document == nil {
		return nil, nil
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
		return nil, err
	}
	return document, nil
}

func (s *DocumentService) ListChildren(ctx context.Context, access core.UserAccess, parentID int64) ([]core.Document, error) {
	store.PageDependsOn(ctx, "documents")
	parent, err := s.documents.Get(ctx, parentID)
	if err != nil {
		return nil, err
	}
	if parent == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, parent.Path, core.RightList); err != nil {
		return nil, err
	}
	children, err := s.documents.ListChildren(ctx, parentID)
	if err != nil {
		return nil, err
	}
	return listableOnly(access, core.ElementDocument, children, func(d core.Document) string { return d.Path }), nil
}

// ListTaggedChildren returns the children of a node that carry a tag,
// with the same rights as ListChildren.
func (s *DocumentService) ListTaggedChildren(ctx context.Context, access core.UserAccess, parentID, tagID int64) ([]core.Document, error) {
	children, err := s.ListChildren(ctx, access, parentID)
	if err != nil {
		return nil, err
	}
	tagged, err := s.documents.ChildIDsByTag(ctx, parentID, tagID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(children, func(child core.Document) bool { return !slices.Contains(tagged, child.ID) }), nil
}

// listableOnly drops rows whose own path the caller may not list: a
// deeper workspace rule can revoke a child the parent's right covers.
func listableOnly[T any](access core.UserAccess, elementType core.ElementType, rows []T, path func(T) string) []T {
	if access.IsAdmin {
		return rows
	}
	kept := rows[:0]
	for _, row := range rows {
		if access.Allows(elementType, path(row), core.RightList) {
			kept = append(kept, row)
		}
	}
	return kept
}

// Get returns a document; it requires can_view.
func (s *DocumentService) Get(ctx context.Context, access core.UserAccess, id int64) (*core.Document, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if document != nil {
		if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
			return nil, err
		}
	}
	return document, nil
}

// Editables returns the published editables of a document.
func (s *DocumentService) Editables(ctx context.Context, access core.UserAccess, id int64) ([]core.DocumentEditable, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if document == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
		return nil, err
	}
	return s.documents.ListEditablesLive(ctx, id)
}

// ListEditablesDraft exposes the working draft for the preview
// (edit-mode rendering).
func (s *DocumentService) ListEditablesDraft(ctx context.Context, access core.UserAccess, id int64) ([]core.DocumentEditable, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if document == nil {
		return nil, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightView); err != nil {
		return nil, err
	}
	return s.documents.ListEditablesDraft(ctx, id)
}

// WorkingEditables is the state editors and bundles continue from: the
// saved working draft, or the live state when nothing is drafted.
// Starting from the live state instead would drop a saved draft with the
// next save.
func (s *DocumentService) WorkingEditables(ctx context.Context, access core.UserAccess, id int64) ([]core.DocumentEditable, error) {
	draft, err := s.ListEditablesDraft(ctx, access, id)
	if err != nil || len(draft) > 0 {
		return draft, err
	}
	return s.documents.ListEditablesLive(ctx, id)
}

// GetPublishedByPath loads a published document by path for the public
// delivery (no rights check — the published state is public).
func (s *DocumentService) GetPublishedByPath(ctx context.Context, path string) (*core.Document, error) {
	document, err := s.documents.GetByPath(ctx, path)
	if err != nil {
		return nil, err
	}
	// A folder has no content to publish; the public site sends its
	// visitors on to the first page inside.
	if document == nil || !document.Published && document.Type != core.DocumentTypeFolder {
		return nil, nil
	}
	return document, nil
}

// ListEditablesPublished returns the live editables for the public
// delivery.
func (s *DocumentService) ListEditablesPublished(ctx context.Context, id int64) ([]core.DocumentEditable, error) {
	return s.documents.ListEditablesLive(ctx, id)
}

// Navigation returns the navigation entries of the site a document
// belongs to: published, non-hidden pages of the site's root document
// (Startseite), recursively and unbounded — subpages become nested
// children, folders render as group entries with their children, link
// documents resolve their target at read time. The active entry
// matches the path and its ancestors. (The tree is acyclic via the
// parent_id foreign key, so the recursion is finite.)
func (s *DocumentService) Navigation(ctx context.Context, document *core.Document) []core.NavEntry {
	entries := []core.NavEntry{}

	// editor-style multi-site: the navigation starts below the site's
	// root document (Startseite) when one is configured.
	site, err := s.documents.GetSite(ctx, document.SiteID)
	if err == nil && site != nil && site.RootDocumentID != nil {
		root, rootErr := s.documents.Get(ctx, *site.RootDocumentID)
		if rootErr == nil && root != nil {
			entries = s.navChildren(ctx, root, document.Path)
		}
		if len(entries) > 0 || root != nil && root.Published && !root.NavHidden {
			return entries
		}
		// Root not published or none configured → fall through to the
		// legacy roots listing.
	}

	roots, err := s.documents.ListRoots(ctx)
	if err != nil {
		return entries
	}
	for _, root := range roots {
		if root.SiteID != document.SiteID || !root.Published || root.NavHidden {
			continue
		}
		if entry, ok := s.navEntry(ctx, &root, document.Path); ok {
			entries = append(entries, entry)
		}
	}
	return entries
}

// NavigationForSite resolves navigation against the domain's site rather
// than the document's original site assignment.
func (s *DocumentService) NavigationForSite(ctx context.Context, document *core.Document, site *core.Site) ([]core.NavEntry, error) {
	if site == nil || site.RootDocumentID == nil {
		return s.Navigation(ctx, document), nil
	}
	root := document
	if document.ID != *site.RootDocumentID {
		var err error
		root, err = s.documents.Get(ctx, *site.RootDocumentID)
		if err != nil {
			return nil, err
		}
		if root == nil {
			return nil, core.ErrNotFound
		}
	}
	entries := s.navChildren(ctx, root, document.Path)
	if err := s.relativeNavigation(ctx, entries, root.Path, site); err != nil {
		return nil, fmt.Errorf("resolve navigation links: %w", err)
	}
	return entries, nil
}

// FolderTargetForSite returns the address of the first menu page inside a
// folder ("" when it has none), also for folders hidden in the menu.
func (s *DocumentService) FolderTargetForSite(ctx context.Context, folder *core.Document, site *core.Site) (string, error) {
	visible := *folder
	visible.NavHidden = false
	// Single lookups do not count the children, which navEntry relies on.
	visible.ChildCount = 1
	entry, ok := s.navEntry(ctx, &visible, "")
	if !ok {
		return "", nil
	}
	rootPath := "/"
	if site != nil && site.RootDocumentID != nil {
		var err error
		if rootPath, err = s.DocumentPath(ctx, *site.RootDocumentID); err != nil {
			return "", err
		}
	}
	entry.Children = nil
	entries := []core.NavEntry{entry}
	if err := s.relativeNavigation(ctx, entries, rootPath, site); err != nil {
		return "", err
	}
	return entries[0].URL, nil
}

// relativeNavigation turns document paths into addresses of the site.
func (s *DocumentService) relativeNavigation(ctx context.Context, entries []core.NavEntry, rootPath string, site *core.Site) error {
	for i := range entries {
		entry := &entries[i]
		switch {
		case entry.TargetDocumentID != nil:
			target, err := s.LinkTargetForSite(ctx, &core.Document{LinkDocumentID: entry.TargetDocumentID}, site)
			if err != nil {
				return err
			}
			entry.URL = target
		case rootPath != "/" && entry.URL == rootPath:
			entry.URL = "/"
		case rootPath != "/" && strings.HasPrefix(entry.URL, rootPath+"/"):
			entry.URL = strings.TrimPrefix(entry.URL, rootPath)
		}
		if err := s.relativeNavigation(ctx, entry.Children, rootPath, site); err != nil {
			return err
		}
	}
	return nil
}

// navChildren builds the navigation entries of a node's children.
func (s *DocumentService) navChildren(ctx context.Context, parent *core.Document, activePath string) []core.NavEntry {
	children, err := s.documents.ListChildren(ctx, parent.ID)
	if err != nil {
		return nil
	}
	entries := make([]core.NavEntry, 0, len(children))
	for _, child := range children {
		if entry, ok := s.navEntry(ctx, &child, activePath); ok {
			entries = append(entries, entry)
		}
	}
	return entries
}

// navEntry builds one navigation entry: pages nest their subpages,
// folders group their children and lead to the first one (no entry
// without visible children, no publishing needed), links resolve their
// target; anything unpublished or hidden is skipped.
func (s *DocumentService) navEntry(ctx context.Context, document *core.Document, activePath string) (core.NavEntry, bool) {
	if document.NavHidden || !document.Published && document.Type != core.DocumentTypeFolder {
		return core.NavEntry{}, false
	}
	// Emails and snippets are no pages: never in the navigation.
	if document.Type == core.DocumentTypeEmail || document.Type == core.DocumentTypeSnippet {
		return core.NavEntry{}, false
	}
	label := document.NavName
	if label == "" {
		label = document.Key
	}
	entry := core.NavEntry{Label: label}
	switch document.Type {
	case core.DocumentTypeLink:
		entry.URL = s.LinkTargetOf(ctx, document)
		entry.TargetDocumentID = document.LinkDocumentID
		entry.Active = false
		if entry.URL == "" {
			return core.NavEntry{}, false
		}
	case core.DocumentTypeFolder:
		if document.ChildCount > 0 {
			entry.Children = s.navChildren(ctx, document, activePath)
		}
		if len(entry.Children) == 0 {
			return core.NavEntry{}, false
		}
		// A folder has no page of its own: it leads to its first page.
		for _, child := range entry.Children {
			if child.URL != "" {
				entry.URL, entry.TargetDocumentID = child.URL, child.TargetDocumentID
				break
			}
		}
		entry.Active = strings.HasPrefix(activePath, document.Path+"/")
	default:
		entry.URL = document.Path
		entry.Active = document.Path == activePath
		if document.ChildCount > 0 {
			entry.Children = s.navChildren(ctx, document, activePath)
		}
		// Ancestors of the open page count as active.
		if !entry.Active && document.Path != "/" && strings.HasPrefix(activePath, document.Path+"/") {
			entry.Active = true
		}
	}
	return entry, true
}

// DocumentPath returns the path of one document for the public root
// resolution (no rights check, no content).
func (s *DocumentService) DocumentPath(ctx context.Context, id int64) (string, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return "", err
	}
	if document == nil {
		return "", core.ErrNotFound
	}
	return document.Path, nil
}

// PublishedDocumentWithEditables loads one published document with its
// live editables for the public error page (no rights check, no draft).
func (s *DocumentService) PublishedDocumentWithEditables(ctx context.Context, id int64) (*core.Document, []core.DocumentEditable, error) {
	document, err := s.documents.Get(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if document == nil || !document.Published {
		return nil, nil, core.ErrNotFound
	}
	editables, err := s.documents.ListEditablesLive(ctx, document.ID)
	if err != nil {
		return nil, nil, err
	}
	return document, editables, nil
}

// WorkingEditableBatch uses the same view check as WorkingEditables.
func (s *DocumentService) WorkingEditableBatch(ctx context.Context, access core.UserAccess, ids []int64) (map[int64][]core.DocumentEditable, error) {
	return s.documents.WorkingEditableBatch(ctx, ids, func(path string) bool {
		return access.Allows(core.ElementDocument, path, core.RightView)
	})
}
