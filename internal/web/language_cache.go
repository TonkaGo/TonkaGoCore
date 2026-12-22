package web

import (
	"context"
	"sync"

	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// Only the read-only catalog is shared. Placeholder values, form data and
// missing-key recording belong to each view. One renderer serves one database.
type languageCache struct {
	mu      sync.Mutex
	entries []languageEntry
}
type languageEntry struct {
	snapshot string
	support  render.LanguageSupport
}

func (s *SiteRenderer) languageSupport(ctx context.Context, language string) render.LanguageSupport {
	c := &s.catalogs
	c.mu.Lock()
	var hit languageEntry
	for _, e := range c.entries {
		if e.support.Language == language {
			hit = e
			break
		}
	}
	c.mu.Unlock()
	if hit.snapshot != "" && store.PageCurrent(ctx, s.State.Pool, hit.snapshot, []string{"shared"}) {
		return hit.support
	}

	// Capture before loading to detect changes committed during a rebuild.
	snapshot := store.PageSnapshot(ctx, s.State.Pool)
	support := s.loadLanguage(ctx, language)
	if snapshot == "" || support.LoadError != nil || !cacheableLanguage(support) {
		return support
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry := languageEntry{snapshot, support}
	for i, e := range c.entries {
		if e.support.Language == language {
			c.entries[i] = entry
			return support
		}
	}
	if len(c.entries) == 4 {
		copy(c.entries, c.entries[1:])
		c.entries = c.entries[:3]
	}
	c.entries = append(c.entries, entry)
	return support
}

// Bound retained text and map entries separately. Larger catalogs still render.
func cacheableLanguage(s render.LanguageSupport) bool {
	remaining, rows := 4<<20, 25000
	for domain, langs := range s.DomainTexts {
		for _, texts := range langs {
			rows -= len(texts)
			if rows < 0 {
				return false
			}
			for key, value := range texts {
				remaining -= len(domain) + len(key) + len(value)
				if remaining < 0 {
					return false
				}
			}
		}
	}
	return true
}
