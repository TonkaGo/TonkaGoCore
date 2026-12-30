package service

// Quick search across documents, assets and objects (editor-style
// global search): OpenSearch when configured, SQL LIKE fallback
// otherwise. The result feeds the studio quick-search modal.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/search"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// QuickSearchService answers global element searches.
type QuickSearchService struct {
	quick  *store.QuickSearch
	engine *search.Service
}

// NewQuickSearchService wires the service; the engine is optional (nil
// disables the index path).
func NewQuickSearchService(quick *store.QuickSearch, engine *search.Service) *QuickSearchService {
	return &QuickSearchService{quick: quick, engine: engine}
}

// QuickSearchHit is the studio-facing search hit.
type QuickSearchHit = store.QuickSearchHit

// DefaultQuickSearchLimit bounds the hits per element kind.
const DefaultQuickSearchLimit = 10

// SearchSelector searches one tree using authoritative subtype and class
// filters, then removes elements the caller cannot view.
func (s *QuickSearchService) SearchSelector(ctx context.Context, access core.UserAccess, kind, term string, types, classes []string, limit int) ([]store.SelectorHit, error) {
	elementType, err := core.ParseElementType(kind)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid selector kind", core.ErrInvalid)
	}
	if err := requireRight(access, elementType, "/", core.RightList); err != nil {
		return nil, err
	}
	allowedTypes := map[core.ElementType][]string{
		core.ElementAsset:    {"folder", "image", "document", "video", "audio", "other"},
		core.ElementDocument: {"folder", "document", "snippet", "link", "email"},
		core.ElementObject:   {"folder", "object"},
	}
	for _, subtype := range types {
		if !slices.Contains(allowedTypes[elementType], subtype) {
			return nil, fmt.Errorf("%w: invalid selector subtype %q", core.ErrInvalid, subtype)
		}
	}
	if len(classes) > 0 && elementType != core.ElementObject {
		return nil, fmt.Errorf("%w: class filter requires objects", core.ErrInvalid)
	}
	term = strings.TrimSpace(term)
	hits := []store.SelectorHit{}
	if term == "" {
		return hits, nil
	}
	if limit < 1 || limit > 50 {
		limit = DefaultQuickSearchLimit
	}
	pattern := "%" + strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(term) + "%"
	const batchSize = 100
	const maxScannedRows = 5000
	scanned := 0
	for offset := int32(0); ; offset += batchSize {
		rows, err := s.quick.SearchSelector(ctx, kind, pattern, types, classes, batchSize, offset)
		if err != nil {
			return nil, fmt.Errorf("selector search: %w", err)
		}
		scanned += len(rows)
		if scanned > maxScannedRows {
			return hits, nil
		}
		for _, row := range rows {
			if access.Allows(elementType, row.Path, core.RightView) {
				hits = append(hits, row)
				if len(hits) == limit {
					return hits, nil
				}
			}
		}
		if len(rows) < batchSize {
			return hits, nil
		}
	}
}

// Search runs a global quick search (list right on "/" required).
func (s *QuickSearchService) Search(ctx context.Context, access core.UserAccess, term string, limit int) ([]QuickSearchHit, error) {
	if err := requireRight(access, core.ElementObject, "/", core.RightList); err != nil {
		return nil, err
	}
	term = strings.TrimSpace(term)
	if term == "" {
		return []QuickSearchHit{}, nil
	}
	if limit < 1 || limit > 50 {
		limit = DefaultQuickSearchLimit
	}
	visible := func(kind, path string) bool {
		elementType, parseErr := core.ParseElementType(kind)
		return parseErr == nil && access.Allows(elementType, path, core.RightView)
	}
	if s.engine != nil && s.engine.Enabled() {
		return s.searchIndex(ctx, access, term, limit*3, visible)
	}
	// SQL fallback: escape LIKE wildcards, wrap in %term%; hits outside
	// the caller's view rights are dropped (parity with SearchSelector).
	pattern := "%" + strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(term) + "%"
	// Hidden rows must not use up the limit (the number of visible
	// hits would reveal matches in paths the caller cannot view), so
	// pages are read until each kind has its limit or is exhausted.
	hits := []QuickSearchHit{}
	counts := map[string]int{}
	done := map[string]bool{}
	const maxQuickSearchPages, batch = 20, 100
	for page := 0; page < maxQuickSearchPages; page++ {
		matched, err := s.quick.Search(ctx, pattern, batch, int32(page*batch))
		if err != nil {
			return nil, err
		}
		perKind := map[string]int{}
		for _, hit := range matched {
			perKind[hit.Kind]++
			if done[hit.Kind] || !visible(hit.Kind, hit.Path) {
				continue
			}
			hits = append(hits, hit)
			counts[hit.Kind]++
			if counts[hit.Kind] >= limit {
				done[hit.Kind] = true
			}
		}
		more := false
		for _, kind := range []string{"document", "asset", "object"} {
			if perKind[kind] < batch {
				done[kind] = true
			}
			more = more || !done[kind]
		}
		if !more {
			break
		}
	}
	return hits, nil
}

// visibleMatches reads pages of matches until 20 visible ones are found.
// Hidden rows must not use up the limit: the number of visible hits would
// reveal matches in paths the caller cannot view.
func visibleMatches[T any](ctx context.Context, page func(limit, offset int32) ([]T, error), visible func(T) bool) ([]T, error) {
	const limit, batch, maxScanned = 20, 100, 5000
	result := make([]T, 0, limit)
	for offset := int32(0); offset < maxScanned; offset += batch {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		matched, err := page(batch, offset)
		if err != nil {
			return nil, err
		}
		for _, item := range matched {
			if !visible(item) {
				continue
			}
			if result = append(result, item); len(result) == limit {
				return result, nil
			}
		}
		if len(matched) < batch {
			break
		}
	}
	return result, nil
}

// searchIndex reads index pages until enough visible hits are found, so
// hidden hits neither use up the limit nor show in the number of hits.
func (s *QuickSearchService) searchIndex(ctx context.Context, access core.UserAccess, term string, limit int, visible func(kind, path string) bool) ([]QuickSearchHit, error) {
	const batch, maxScanned = 100, 1000
	hits := []QuickSearchHit{}
	for offset := 0; offset < maxScanned; offset += batch {
		result, err := s.engine.Search(ctx, search.Query{Term: term, Limit: batch, Offset: offset})
		if err != nil {
			return nil, err
		}
		var paths map[store.SearchTarget]string
		if !access.IsAdmin && len(result.Hits) > 0 {
			if s.quick == nil {
				return nil, core.ErrForbidden
			}
			targets := make([]store.SearchTarget, len(result.Hits))
			for i, hit := range result.Hits {
				targets[i] = store.SearchTarget{Kind: hit.Kind, ID: hit.ID}
			}
			paths, err = s.quick.CurrentPaths(ctx, targets)
			if err != nil {
				return nil, err
			}
		}
		for _, hit := range result.Hits {
			// Judge the hit by its current path (a move may not be
			// reindexed yet).
			current := hit.Path
			if !access.IsAdmin {
				path, found := paths[store.SearchTarget{Kind: hit.Kind, ID: hit.ID}]
				if !found {
					continue
				}
				current = path
			}
			if !visible(hit.Kind, current) {
				continue
			}
			hits = append(hits, QuickSearchHit{
				Kind: hit.Kind, ID: hit.ID, Path: current, Title: hit.Title, Published: hit.Published,
			})
			if len(hits) == limit {
				return hits, nil
			}
		}
		if len(result.Hits) < batch {
			break
		}
	}
	return hits, nil
}

// PublicPages returns the current path of those documents that visitors
// may find in the website search: published pages and links.
func (s *QuickSearchService) PublicPages(ctx context.Context, ids []int64) (map[int64]string, error) {
	if s == nil || s.quick == nil {
		return nil, fmt.Errorf("document lookup unavailable")
	}
	return s.quick.PublicPages(ctx, ids)
}

// Enabled reports whether a search backend (index or SQL fallback) is
// wired (the studio shows the search entry only then).
func (s *QuickSearchService) Enabled() bool {
	return s.quick != nil
}
