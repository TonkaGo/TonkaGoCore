package service

// DependenciesService exposes requires/required-by edges (ReferenceCMS
// style): the studio can show them before a delete; the delete guard
// uses them to refuse accidental removals.

import (
	"context"

	"github.com/tonkago/tonkago/internal/core"
)

// DependenciesStore is the persistence the service needs.
type DependenciesStore interface {
	Requires(ctx context.Context, kind string, id int64) ([]core.DependencyEdge, error)
	RequiredBy(ctx context.Context, kind string, id int64) ([]core.DependencyEdge, error)
	WithPaths(ctx context.Context, edges []core.DependencyEdge) []core.DependencyEdge
}

// DependenciesService computes the dependency graph.
type DependenciesService struct {
	store DependenciesStore
}

// NewDependenciesService wires the service.
func NewDependenciesService(store DependenciesStore) *DependenciesService {
	return &DependenciesService{store: store}
}

// Requires lists the elements this element points to.
func (s *DependenciesService) Requires(ctx context.Context, access core.UserAccess, kind string, id int64, path string) ([]core.DependencyEdge, error) {
	if err := requireRight(access, elementCoreKind(kind), path, core.RightView); err != nil {
		return nil, err
	}
	edges, err := s.store.Requires(ctx, kind, id)
	if err != nil {
		return nil, err
	}
	if edges == nil {
		edges = []core.DependencyEdge{}
	}
	return s.store.WithPaths(ctx, edges), nil
}

// RequiredBy lists the elements referencing this element.
func (s *DependenciesService) RequiredBy(ctx context.Context, access core.UserAccess, kind string, id int64, path string) ([]core.DependencyEdge, error) {
	if err := requireRight(access, elementCoreKind(kind), path, core.RightView); err != nil {
		return nil, err
	}
	edges, err := s.store.RequiredBy(ctx, kind, id)
	if err != nil {
		return nil, err
	}
	if edges == nil {
		edges = []core.DependencyEdge{}
	}
	return s.store.WithPaths(ctx, edges), nil
}
