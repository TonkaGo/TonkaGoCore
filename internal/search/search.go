// Package search indexes and searches the elements of the CMS
// (ReferenceCMS Generic-Data-Index style): documents, assets and objects go
// into one element index; the studio gets a global search and the
// public site a search endpoint. OpenSearch is the first backend; the
// interfaces are deliberately small so other engines slot in.
package search

import (
	"context"
	"fmt"
	"time"
)

// Element kinds of the index (mirrors the studio API kinds).
const (
	KindDocument = "document"
	KindAsset    = "asset"
	KindObject   = "object"
)

// Element is one indexable element (the projection the index stores).
type Element struct {
	Kind      string         `json:"kind"`
	ID        int64          `json:"id"`
	Path      string         `json:"path"`
	Title     string         `json:"title,omitempty"`
	Language  string         `json:"language,omitempty"`
	Published bool           `json:"published"`
	Content   map[string]any `json:"content,omitempty"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// Hit is one search result.
type Hit struct {
	Kind      string  `json:"kind"`
	ID        int64   `json:"id"`
	Path      string  `json:"path"`
	Title     string  `json:"title,omitempty"`
	Published bool    `json:"published"`
	Score     float64 `json:"score"`
}

// Result is one search response.
type Result struct {
	Hits       []Hit `json:"hits"`
	Total      int   `json:"total"`
	Limit      int   `json:"limit"`
	Offset     int   `json:"offset"`
	TookMillis int64 `json:"took_ms"`
}

// Query is one search request. Term is plain text (the backend escapes
// reserved characters).
type Query struct {
	Term          string
	Kinds         []string // empty = all kinds
	PublishedOnly bool     // public site search only sees published elements
	Limit         int      // default 25, max 100
	Offset        int
}

// Indexer writes elements into the index.
type Indexer interface {
	Index(ctx context.Context, element Element) error
	Remove(ctx context.Context, kind string, id int64) error
	Clear(ctx context.Context) error
}

// Searcher queries the index.
type Searcher interface {
	Search(ctx context.Context, query Query) (Result, error)
}

// Engine combines both directions (OpenSearch implements both; tests
// can use separate fakes).
type Engine interface {
	Indexer
	Searcher
	// Ping reports whether the backend is reachable.
	Ping(ctx context.Context) error
}

// perPage normalizes limit/offset.
func perPage(limit, offset int) (int, int) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

// ErrSearchUnavailable reports a backend that cannot be reached.
var ErrSearchUnavailable = fmt.Errorf("search backend unavailable")
