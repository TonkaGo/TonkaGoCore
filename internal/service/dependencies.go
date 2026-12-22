package service

// DependenciesService exposes requires/required-by edges (editor
// style): the studio can show them before a delete; the delete guard
// uses them to refuse accidental removals.

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// DependenciesStore is the persistence the service needs.
type DependenciesStore interface {
	Requires(ctx context.Context, kind string, id int64) ([]core.DependencyEdge, error)
	RequiredBy(ctx context.Context, kind string, id int64) ([]core.DependencyEdge, error)
	WithPaths(ctx context.Context, edges []core.DependencyEdge) []core.DependencyEdge
}

// subtreeChildrenStore optionally exposes the direct children of an
// element. The real store implements it, so the delete guard can
// walk the whole subtree even when the tree services are not wired
// (tests that replace the dependencies service). It mirrors
// store.SubtreeChild to avoid an import cycle.
type subtreeChildrenStore interface {
	ListSubtreeChildren(ctx context.Context, kind string, parentID int64) ([]store.SubtreeChild, error)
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
	store     DependenciesStore
	objects   *ObjectService
	documents *DocumentService
	assets    *AssetService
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

// SetTreeServices wires the document and asset services so delete
// guards can walk the whole subtree that is about to disappear.
func (s *DependenciesService) SetTreeServices(documents *DocumentService, assets *AssetService) {
	s.documents = documents
	s.assets = assets
	if assets != nil {
		assets.dependencies = s
	}
}

func (s *DependenciesService) guardDeletion(ctx context.Context, kind string, id int64, path string, action func() error) error {
	return s.WithTargetLock(ctx, kind, id, func() error {
		members, err := s.subtreeMembers(ctx, kind, id, path)
		if err != nil {
			return err
		}
		return s.withMemberTargetLocks(ctx, kind, id, members, func() error {
			// Re-walk under the member locks: a concurrent create
			// inside the subtree must not slip past the check.
			fresh, err := s.subtreeMembers(ctx, kind, id, path)
			if err != nil {
				return err
			}
			if len(fresh) != len(members) {
				return fmt.Errorf("%w: Elementbaum hat sich geändert, bitte erneut löschen", core.ErrConflict)
			}
			for _, member := range fresh {
				memberKind, memberID, memberPath := member.kind, member.id, member.path
				edges, err := s.RequiredBy(ctx, core.UserAccess{IsAdmin: true}, memberKind, memberID, memberPath)
				if err != nil {
					return err
				}
				for _, edge := range edges {
					// Edges from inside the doomed subtree die with it;
					// edges from outside block the deletion.
					if s.edgeFromInside(ctx, memberKind, edge, fresh) {
						continue
					}
					return fmt.Errorf("%w: Element wird von anderen Elementen verwendet", core.ErrConflict)
				}
			}
			return action()
		})
	})
}

// withMemberTargetLocks serializes the deletion check with relation
// writes to every subtree member: locks are taken in lock-key order
// (the root is already held by the caller) so concurrent guards
// cannot deadlock each other.
func (s *DependenciesService) withMemberTargetLocks(ctx context.Context, rootKind string, rootID int64, members []subtreeMember, action func() error) error {
	// One transaction on one connection for all member locks (the
	// store sorts the keys): a large subtree must not open one
	// database connection per member.
	if locker, ok := s.store.(interface {
		WithTargetLocks(context.Context, []store.TargetRef, func() error) error
	}); ok {
		targets := make([]store.TargetRef, 0, len(members))
		for _, member := range members {
			if member.kind == rootKind && member.id == rootID {
				continue
			}
			targets = append(targets, store.TargetRef{Kind: member.kind, ID: member.id})
		}
		if len(targets) == 0 {
			return action()
		}
		return locker.WithTargetLocks(ctx, targets, action)
	}
	sorted := append([]subtreeMember(nil), members...)
	sort.Slice(sorted, func(i, j int) bool {
		return core.RelationTargetLockKey(sorted[i].kind, sorted[i].id) < core.RelationTargetLockKey(sorted[j].kind, sorted[j].id)
	})
	var run func(index int) error
	run = func(index int) error {
		if index >= len(sorted) {
			return action()
		}
		member := sorted[index]
		if member.kind == rootKind && member.id == rootID {
			return run(index + 1)
		}
		return s.WithTargetLock(ctx, member.kind, member.id, func() error {
			return run(index + 1)
		})
	}
	return run(0)
}

type subtreeMember struct {
	kind string
	id   int64
	path string
}

// subtreeMembers returns the root plus every descendant of the
// deletion target - the set whose outgoing references die with the
// subtree. The walk prefers the wired tree services and falls back
// to the store's own child listing, so unwired services (tests that
// replace the dependencies service) still cover the subtree.
func (s *DependenciesService) subtreeMembers(ctx context.Context, kind string, id int64, path string) ([]subtreeMember, error) {
	members := []subtreeMember{{kind: kind, id: id, path: path}}
	admin := core.UserAccess{IsAdmin: true}
	var walk func(parentID int64) error
	switch kind {
	case core.ElementKindDocument:
		if s.documents != nil {
			walk = func(parentID int64) error {
				children, err := s.documents.ListChildren(ctx, admin, parentID)
				if err != nil {
					return err
				}
				for i := range children {
					members = append(members, subtreeMember{kind: kind, id: children[i].ID, path: children[i].Path})
					if err := walk(children[i].ID); err != nil {
						return err
					}
				}
				return nil
			}
		}
	case core.ElementKindAsset:
		if s.assets != nil {
			walk = func(parentID int64) error {
				children, err := s.assets.ListChildren(ctx, admin, parentID)
				if err != nil {
					return err
				}
				for i := range children {
					members = append(members, subtreeMember{kind: kind, id: children[i].ID, path: children[i].Path})
					if err := walk(children[i].ID); err != nil {
						return err
					}
				}
				return nil
			}
		}
	case core.ElementKindObject:
		if s.objects != nil {
			walk = func(parentID int64) error {
				children, err := s.objects.ListChildren(ctx, admin, parentID)
				if err != nil {
					return err
				}
				for i := range children {
					members = append(members, subtreeMember{kind: kind, id: children[i].ID, path: children[i].Path})
					if err := walk(children[i].ID); err != nil {
						return err
					}
				}
				return nil
			}
		}
	}
	if walk == nil {
		if store, ok := s.store.(subtreeChildrenStore); ok {
			walk = func(parentID int64) error {
				children, err := store.ListSubtreeChildren(ctx, kind, parentID)
				if err != nil {
					return err
				}
				for i := range children {
					members = append(members, subtreeMember{kind: children[i].Kind, id: children[i].ID, path: children[i].Path})
					if err := walk(children[i].ID); err != nil {
						return err
					}
				}
				return nil
			}
		} else {
			return members, nil
		}
	}
	if err := walk(id); err != nil {
		return nil, err
	}
	return members, nil
}

// edgeFromInside reports whether the referencing element itself is
// part of the doomed subtree (references inside the subtree do not
// block its deletion). The source path is resolved per kind; object
// edges carry no path, so they are resolved through the object
// service when wired.
func (s *DependenciesService) edgeFromInside(ctx context.Context, memberKind string, edge core.DependencyEdge, members []subtreeMember) bool {
	if members == nil {
		return false
	}
	sourceKind := edge.TargetKind
	if sourceKind == "" {
		sourceKind = memberKind
	}
	for _, member := range members {
		if member.kind == sourceKind && member.id == edge.TargetID {
			return true
		}
	}
	// Document and asset edges carry TargetPath; a path under the
	// subtree root belongs to a member we may have missed.
	if edge.TargetPath != "" {
		for _, member := range members {
			if member.kind != sourceKind {
				continue
			}
			if edge.TargetPath == member.path || strings.HasPrefix(edge.TargetPath, member.path+"/") {
				return true
			}
		}
	}
	// Object edges carry no path: resolve the source object and
	// check whether it sits below a member.
	if sourceKind == core.ElementKindObject && s.objects != nil {
		object, err := s.objects.Get(ctx, core.UserAccess{IsAdmin: true}, edge.TargetID)
		if err == nil && object != nil && object.ParentID != nil {
			parentPath := dependencyParentPathOf(object.Path)
			for _, member := range members {
				if member.kind == core.ElementKindObject && (parentPath == member.path || strings.HasPrefix(parentPath, member.path+"/")) {
					return true
				}
			}
		}
	}
	return false
}

func dependencyParentPathOf(path string) string {
	idx := strings.LastIndex(path, "/")
	if idx <= 0 {
		return "/"
	}
	return path[:idx]
}

// filterDependencyEdges drops edges whose other element sits
// outside the caller's view rights (admins see everything, so the
// internal delete guard is unaffected).
func filterDependencyEdges(access core.UserAccess, edges []core.DependencyEdge) []core.DependencyEdge {
	if access.IsAdmin {
		return edges
	}
	filtered := make([]core.DependencyEdge, 0, len(edges))
	for _, edge := range edges {
		if edge.TargetPath == "" {
			continue
		}
		if access.Allows(elementCoreKind(edge.TargetKind), edge.TargetPath, core.RightView) {
			filtered = append(filtered, edge)
		}
	}
	return filtered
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
			return filterDependencyEdges(access, s.store.WithPaths(ctx, edges)), nil
		}
	}
	edges, err := s.store.Requires(ctx, kind, id)
	if err != nil {
		return nil, err
	}
	if edges == nil {
		edges = []core.DependencyEdge{}
	}
	return filterDependencyEdges(access, s.store.WithPaths(ctx, edges)), nil
}

// RequiredBySubtree lists the edges from OUTSIDE the subtree rooted
// at the element into any of its members - exactly the references
// that block a recursive deletion. References from inside the
// subtree are omitted (they die with it).
func (s *DependenciesService) RequiredBySubtree(ctx context.Context, access core.UserAccess, kind string, id int64, path string) ([]core.DependencyEdge, error) {
	if err := requireRight(access, elementCoreKind(kind), path, core.RightView); err != nil {
		return nil, err
	}
	members, err := s.subtreeMembers(ctx, kind, id, path)
	if err != nil {
		return nil, err
	}
	out := []core.DependencyEdge{}
	for _, member := range members {
		edges, err := s.store.RequiredBy(ctx, member.kind, member.id)
		if err != nil {
			return nil, err
		}
		for _, edge := range edges {
			if s.edgeFromInside(ctx, member.kind, edge, members) {
				continue
			}
			out = append(out, edge)
		}
	}
	return filterDependencyEdges(access, s.store.WithPaths(ctx, out)), nil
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
	return filterDependencyEdges(access, s.store.WithPaths(ctx, edges)), nil
}

// The absence of a link is meaningful only with unrestricted visibility.
func (s *DependenciesService) gridTargets(ctx context.Context, access core.UserAccess, kind string) (map[int64]bool, error) {
	if s == nil || !access.IsAdmin {
		return nil, nil
	}
	source, ok := s.store.(interface {
		GridTargets(context.Context, string) (map[int64]bool, error)
	})
	if !ok {
		return nil, nil
	}
	return source.GridTargets(ctx, kind)
}
