package service

// Quick search across documents, assets and objects (ReferenceCMS-style
// global search): OpenSearch when configured, SQL LIKE fallback
// otherwise. The result feeds the studio quick-search modal.

import (
	"context"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/search"
	"github.com/tonkago/tonkago/internal/store"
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
	if s.engine != nil && s.engine.Enabled() {
		result, err := s.engine.Search(ctx, search.Query{Term: term, Limit: limit * 3})
		if err != nil {
			return nil, err
		}
		hits := make([]QuickSearchHit, 0, len(result.Hits))
		for _, hit := range result.Hits {
			hits = append(hits, QuickSearchHit{
				Kind: hit.Kind, ID: hit.ID, Path: hit.Path, Title: hit.Title, Published: hit.Published,
			})
		}
		return hits, nil
	}
	// SQL fallback: escape LIKE wildcards, wrap in %term%.
	pattern := "%" + strings.NewReplacer("%", "\\%", "_", "\\_").Replace(term) + "%"
	return s.quick.Search(ctx, pattern, int32(limit))
}

// Enabled reports whether a search backend (index or SQL fallback) is
// wired (the studio shows the search entry only then).
func (s *QuickSearchService) Enabled() bool {
	return s.quick != nil
}
