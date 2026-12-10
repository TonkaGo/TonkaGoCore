package service

// DependenciesService exposes requires/required-by edges (editor
// style): the studio can show them before a delete; the delete guard
// uses them to refuse accidental removals.

import (
	"context"
	"fmt"

	"github.com/tonkago/tonkago/internal/core"
)

// DependenciesStore is the persistence the service needs.
type DependenciesStore interface {
	Requires(ctx context.Context, kind string, id int64) ([]core.DependencyEdge, error)
	RequiredBy(ctx context.Context, kind string, id int64) ([]core.DependencyEdge, error)
	WithPaths(ctx context.Context, edges []core.DependencyEdge) []core.DependencyEdge
}

// WithTargetLock holds the relation-target lock for a guarded deletion.
func (s *DependenciesService) WithTargetLock(ctx context.Context, kind string, id int64, action func() error) error {
	locker, ok := s.store.(interface {
		WithTargetLock(context.Context, string, int64, func() error) error
	})
	if !ok {
		return fmt.Errorf("dependency store does not support target locking")
	}
	return locker.WithTargetLock(ctx, kind, id, action)
}

// DependenciesService computes the dependency graph.
type DependenciesService struct {
	store   DependenciesStore
	objects *ObjectService
}

// NewDependenciesService wires the service.
func NewDependenciesService(store DependenciesStore) *DependenciesService {
	return &DependenciesService{store: store}
}

// SetObjectService enables inherited object dependency resolution.
func (s *DependenciesService) SetObjectService(objects *ObjectService) {
	s.objects = objects
	objects.dependencies = s
}

func (s *DependenciesService) guardDeletion(ctx context.Context, kind string, id int64, path string, action func() error) error {
	return s.WithTargetLock(ctx, kind, id, func() error {
		edges, err := s.RequiredBy(ctx, core.UserAccess{IsAdmin: true}, kind, id, path)
		if err != nil {
			return err
		}
		if len(edges) > 0 {
			return fmt.Errorf("%w: Element wird von anderen Elementen verwendet", core.ErrConflict)
		}
		return action()
	})
}

// Requires lists the elements this element points to.
func (s *DependenciesService) Requires(ctx context.Context, access core.UserAccess, kind string, id int64, path string) ([]core.DependencyEdge, error) {
	if err := requireRight(access, elementCoreKind(kind), path, core.RightView); err != nil {
		return nil, err
	}
	if kind == core.ElementKindObject && s.objects != nil {
		object, err := s.objects.Get(ctx, access, id)
		if err != nil {
			return nil, err
		}
		if object == nil {
			return nil, core.ErrNotFound
		}
		if object.InheritParent {
			working, err := s.objects.InheritedWorkingState(ctx, access, id)
			if err != nil {
				return nil, err
			}
			relations, err := s.objects.inheritanceOwnRelations(ctx, access, working.Definition, working.EffectiveData)
			if err != nil {
				return nil, err
			}
			edges := make([]core.DependencyEdge, 0, len(relations))
			for _, relation := range relations {
				edges = append(edges, core.DependencyEdge{
					Kind: "requires", TargetKind: relation.TargetType, TargetID: relation.TargetID, FieldName: relation.FieldName,
				})
			}
			return s.store.WithPaths(ctx, edges), nil
		}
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
