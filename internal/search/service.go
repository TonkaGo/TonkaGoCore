package search

// SearchService drives the index: it holds the engine plus the
// element loaders and implements event-driven indexing (wired in
// app.go) and full reindexing as a background job.

import (
	"context"
	"fmt"
	"strings"
)

// ElementLoader returns the current element projections of one kind
// (all of them, published or not).
type ElementLoader func(ctx context.Context) ([]Element, error)

// Service indexes and searches via the engine.
type Service struct {
	engine  Engine
	loaders []ElementLoader
}

// NewService wires the service; at least one loader enables reindexing.
func NewService(engine Engine, loaders ...ElementLoader) *Service {
	return &Service{engine: engine, loaders: loaders}
}

// Enabled reports whether a backend is configured.
func (s *Service) Enabled() bool {
	return s != nil && s.engine != nil
}

// Search runs one query (nil-safe: disabled service returns no hits).
func (s *Service) Search(ctx context.Context, query Query) (Result, error) {
	if !s.Enabled() {
		return Result{}, nil
	}
	return s.engine.Search(ctx, query)
}

// IndexElement stores one projection (used by the event wiring).
func (s *Service) IndexElement(ctx context.Context, element Element) error {
	if !s.Enabled() {
		return nil
	}
	return s.engine.Index(ctx, element)
}

// RemoveElement deletes one projection.
func (s *Service) RemoveElement(ctx context.Context, kind string, id int64) error {
	if !s.Enabled() {
		return nil
	}
	return s.engine.Remove(ctx, kind, id)
}

// ReindexAll clears the index and reloads every element; it returns
// the number of indexed elements.
func (s *Service) ReindexAll(ctx context.Context) (int64, error) {
	if !s.Enabled() {
		return 0, fmt.Errorf("search backend not configured")
	}
	if len(s.loaders) == 0 {
		return 0, fmt.Errorf("no element loaders wired")
	}
	if err := s.engine.Clear(ctx); err != nil {
		return 0, fmt.Errorf("clear index: %w", err)
	}
	var indexed int64
	for _, loader := range s.loaders {
		elements, err := loader(ctx)
		if err != nil {
			return indexed, fmt.Errorf("load elements: %w", err)
		}
		for _, element := range elements {
			if err := s.engine.Index(ctx, element); err != nil {
				return indexed, fmt.Errorf("index %s %d: %w", element.Kind, element.ID, err)
			}
			indexed++
		}
	}
	return indexed, nil
}

// Ping reports backend reachability.
func (s *Service) Ping(ctx context.Context) error {
	if !s.Enabled() {
		return fmt.Errorf("search backend not configured")
	}
	return s.engine.Ping(ctx)
}

// KindsFromParam parses a comma separated kinds filter.
func KindsFromParam(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	kinds := []string{}
	for _, kind := range strings.Split(raw, ",") {
		kind = strings.TrimSpace(kind)
		switch kind {
		case KindDocument, KindAsset, KindObject:
			kinds = append(kinds, kind)
		}
	}
	return kinds
}
