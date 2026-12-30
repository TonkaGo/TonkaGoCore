package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/events"
	"github.com/TonkaGo/TonkaGoCore/internal/hooks"
)

// Rename changes the key of an object and updates its path. Children
// keep their paths until the subtree move lands; the rename is refused
// for locked nodes.
func (s *ObjectService) Rename(ctx context.Context, access core.UserAccess, objectID int64, newKey string) (core.Object, error) {
	object, err := s.objects.Get(ctx, objectID)
	if err != nil {
		return core.Object{}, err
	}
	if object == nil {
		return core.Object{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightRename); err != nil {
		return core.Object{}, err
	}
	// A rename changes the path: require view on the source too, so an
	// object the caller cannot see does not become visible under a new
	// key that falls under a grant they hold.
	if err := requireRight(access, core.ElementObject, object.Path, core.RightView); err != nil {
		return core.Object{}, err
	}
	if object.Locked {
		return core.Object{}, fmt.Errorf("%w: Object is locked", core.ErrConflict)
	}
	if err := validateKey(newKey); err != nil {
		return core.Object{}, err
	}
	newPath := object.Path[:len(object.Path)-len(object.Key)] + newKey
	if err := s.requireSubtreeRename(ctx, access, *object); err != nil {
		return core.Object{}, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionRename, objectID, object.Path, access.UserID); err != nil {
		return core.Object{}, err
	}
	renamed, err := s.objects.Rename(ctx, objectID, newKey, newPath, object.Path)
	if err == nil {
		s.emitEvent(events.Event{Type: events.TypeObjectRenamed, Kind: events.KindObject, ID: objectID})
		runHookAfterData(s.hooks, ctx, core.ElementKindObject, hooks.ActionRename, objectID, renamed.Path, access.UserID, movedData(object.Path, renamed.Path))
	}
	return renamed, err
}

// requireSubtreeRename checks every descendant of a folder that a move
// or rename re-paths: the rename and view rights on each, so that a
// restriction deeper in the tree cannot be shed by moving the parent
// (neither a rename restriction nor the ability to see the object).
func (s *ObjectService) requireSubtreeRename(ctx context.Context, access core.UserAccess, root core.Object) error {
	if root.Type != core.ObjectTypeFolder {
		return nil
	}
	subtree, err := s.objectSubtree(ctx, root)
	if err != nil {
		return err
	}
	for _, node := range subtree {
		// A locked descendant would change its path with the folder.
		if node.ID != root.ID && node.Locked {
			return fmt.Errorf("%w: Object is locked: %s", core.ErrConflict, node.Path)
		}
		if access.IsAdmin {
			continue
		}
		if err := requireRight(access, core.ElementObject, node.Path, core.RightRename); err != nil {
			return err
		}
		if err := requireRight(access, core.ElementObject, node.Path, core.RightView); err != nil {
			return err
		}
	}
	return nil
}

// SetLocked toggles the write protection of an object; locked objects
// refuse saves and renames until unlocked.
func (s *ObjectService) SetLocked(ctx context.Context, access core.UserAccess, objectID int64, locked bool) (core.Object, error) {
	object, err := s.objects.Get(ctx, objectID)
	if err != nil {
		return core.Object{}, err
	}
	if object == nil {
		return core.Object{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightSave); err != nil {
		return core.Object{}, err
	}
	return s.objects.SetLocked(ctx, objectID, locked)
}

// Reorder changes only the sort order of one complete sibling list. It
// never changes parent_id, so inherited objects remain under their parent.
func (s *ObjectService) Reorder(ctx context.Context, access core.UserAccess, parentID *int64, ids []int64) error {
	if len(ids) == 0 {
		return fmt.Errorf("%w: at least one object required", core.ErrInvalid)
	}

	var siblings []core.Object
	if parentID == nil {
		if err := requireRight(access, core.ElementObject, "/", core.RightSave); err != nil {
			return err
		}
		var err error
		siblings, err = s.objects.ListRoots(ctx)
		if err != nil {
			return err
		}
	} else {
		parent, err := s.objects.Get(ctx, *parentID)
		if err != nil {
			return err
		}
		if parent == nil {
			return core.ErrNotFound
		}
		if err := requireRight(access, core.ElementObject, parent.Path, core.RightSave); err != nil {
			return err
		}
		siblings, err = s.objects.ListChildren(ctx, *parentID)
		if err != nil {
			return err
		}
	}

	if len(ids) != len(siblings) {
		return fmt.Errorf("%w: Sort order must include all siblings", core.ErrConflict)
	}
	byID := make(map[int64]core.Object, len(siblings))
	for _, sibling := range siblings {
		byID[sibling.ID] = sibling
	}
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if _, duplicate := seen[id]; duplicate {
			return fmt.Errorf("%w: duplicate object ID in sort order", core.ErrInvalid)
		}
		seen[id] = struct{}{}
		sibling, found := byID[id]
		if !found {
			return fmt.Errorf("%w: Object %d does not belong under this parent", core.ErrConflict, id)
		}
		if sibling.Locked {
			return fmt.Errorf("%w: Object %s is locked", core.ErrConflict, sibling.Key)
		}
	}
	return s.objects.Reorder(ctx, parentID, ids)
}

// Move moves an object below a new parent folder; locked objects refuse
// the move and cycles are refused. The subtree paths update in one
// transaction (ARCHITECTURE.md §5).
func (s *ObjectService) Move(ctx context.Context, access core.UserAccess, objectID int64, parentID *int64) (core.Object, error) {
	object, err := s.objects.Get(ctx, objectID)
	if err != nil {
		return core.Object{}, err
	}
	if object == nil {
		return core.Object{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightRename); err != nil {
		return core.Object{}, err
	}
	// A move changes the path: require view on the source too, so an
	// object the caller cannot see does not become visible at its new
	// place (descendants are checked in requireSubtreeRename below).
	if err := requireRight(access, core.ElementObject, object.Path, core.RightView); err != nil {
		return core.Object{}, err
	}
	if err := requireSupportedObjectWrite(object); err != nil {
		return core.Object{}, err
	}
	if object.Locked {
		return core.Object{}, fmt.Errorf("%w: Object is locked", core.ErrConflict)
	}

	var parent *core.Object
	if parentID != nil {
		parent, err = s.objects.Get(ctx, *parentID)
		if err != nil {
			return core.Object{}, err
		}
		if parent == nil {
			return core.Object{}, core.ErrNotFound
		}
		if parent.Type != core.ObjectTypeFolder {
			return core.Object{}, fmt.Errorf("%w: Target is not suitable for this action", core.ErrConflict)
		}
		// Cycle: the target must not sit below the source.
		if strings.HasPrefix(parent.Path+"/", object.Path+"/") {
			return core.Object{}, fmt.Errorf("%w: Target is below the source", core.ErrConflict)
		}
	}
	var newPath string
	if parent != nil {
		newPath = parent.Path + "/" + object.Key
	} else if object.ParentID != nil {
		newPath = "/" + object.Key
	} else {
		// Already a root node with no target: nothing to do.
		return *object, nil
	}
	if newPath == object.Path {
		return *object, nil
	}
	targetPath := "/"
	if parent != nil {
		targetPath = parent.Path
	}
	if err := requireRight(access, core.ElementObject, targetPath, core.RightCreate); err != nil {
		return core.Object{}, err
	}
	if existing, err := s.objects.GetByPath(ctx, newPath); err != nil {
		return core.Object{}, err
	} else if existing != nil && existing.ID != objectID {
		return core.Object{}, fmt.Errorf("%w: Destination is already occupied", core.ErrConflict)
	}
	if err := s.requireSubtreeRename(ctx, access, *object); err != nil {
		return core.Object{}, err
	}
	if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionMove, objectID, object.Path, access.UserID); err != nil {
		return core.Object{}, err
	}
	if err := s.objects.MoveObject(ctx, objectID, parentID, newPath, object.Path); err != nil {
		return core.Object{}, err
	}
	moved, err := s.objects.Get(ctx, objectID)
	if err != nil {
		return core.Object{}, err
	}
	if moved == nil {
		return core.Object{}, core.ErrNotFound
	}
	s.emitEvent(events.Event{Type: events.TypeObjectMoved, Kind: events.KindObject, ID: objectID})
	runHookAfterData(s.hooks, ctx, core.ElementKindObject, hooks.ActionMove, objectID, moved.Path, access.UserID, movedData(object.Path, moved.Path))
	return *moved, nil
}

// Delete removes an object without children together with its versions
// and drafts (rule 11); it requires can_delete on the object path.
func (s *ObjectService) Delete(ctx context.Context, access core.UserAccess, objectID int64) error {
	return s.deleteWithAccess(ctx, access, objectID, false)
}

// DeleteForced is used after the admin dependency guard or an explicit
// force request. It still checks the caller's deletion permission.
func (s *ObjectService) DeleteForced(ctx context.Context, access core.UserAccess, objectID int64) error {
	return s.deleteWithAccess(ctx, access, objectID, true)
}

func (s *ObjectService) deleteWithAccess(ctx context.Context, access core.UserAccess, objectID int64, force bool) error {
	object, err := s.objects.Get(ctx, objectID)
	if err != nil {
		return err
	}
	if object == nil {
		return core.ErrNotFound
	}
	if err := requireRight(access, core.ElementObject, object.Path, core.RightDelete); err != nil {
		return err
	}
	return s.deleteObjectGuarded(ctx, object, access, access.UserID, force)
}

func (s *ObjectService) deleteObjectGuarded(ctx context.Context, object *core.Object, access core.UserAccess, userID int64, force bool) error {
	if !force && s.dependencies != nil {
		return s.dependencies.guardDeletion(ctx, core.ElementKindObject, object.ID, object.Path, func() error {
			return s.deleteObject(ctx, object, access, userID)
		})
	}
	return s.deleteObject(ctx, object, access, userID)
}

func (s *ObjectService) deleteObject(ctx context.Context, object *core.Object, access core.UserAccess, userID int64) error {
	// Deleting a folder deletes the whole subtree (objects with
	// their versions, drafts and extras). Referenced documents and
	// assets are never deleted with it; external references to
	// elements inside the subtree are refused by the dependency
	// guard. Inheriting descendants die with the subtree, so no
	// survivor can lose its inheritance parent.
	subtree, err := s.objectSubtree(ctx, *object)
	if err != nil {
		return err
	}
	for i := range subtree {
		if err := requireRight(access, core.ElementObject, subtree[i].Path, core.RightDelete); err != nil {
			return err
		}
	}
	// Locked objects are write-protected like locked assets: neither
	// they nor a folder holding one can be deleted.
	for i := range subtree {
		if subtree[i].Locked {
			return fmt.Errorf("%w: Object is locked: %s", core.ErrConflict, subtree[i].Path)
		}
	}
	ids := make([]int64, len(subtree))
	for i := range subtree {
		ids[i] = subtree[i].ID
	}
	if err := s.objects.CheckEditors(ctx, ids, access.UserID); err != nil {
		return err
	}
	for i := range subtree {
		if err := runHookBefore(s.hooks, ctx, core.ElementKindObject, hooks.ActionDelete, subtree[i].ID, subtree[i].Path, userID); err != nil {
			return err
		}
	}
	for i := range subtree {
		s.recycleSnapshot(ctx, &subtree[i], userID)
	}
	if err := s.objects.DeleteSubtree(ctx, ids); err != nil {
		return err
	}
	for i := range subtree {
		if _, err := s.versions.DeleteAll(ctx, core.ElementObject, subtree[i].ID); err != nil {
			return err
		}
		if _, err := s.versions.DeleteDraftsForElement(ctx, core.ElementObject, subtree[i].ID); err != nil {
			return err
		}
		s.cleanupExtras(ctx, subtree[i].ID)
	}
	for i := range subtree {
		s.emitEvent(events.Event{Type: events.TypeObjectDeleted, Kind: events.KindObject, ID: subtree[i].ID})
		runHookAfter(s.hooks, ctx, core.ElementKindObject, hooks.ActionDelete, subtree[i].ID, subtree[i].Path, userID)
	}
	return nil
}

// objectSubtree returns root plus all descendants, descendants
// first (deepest first) so parents never outlive their children.
func (s *ObjectService) objectSubtree(ctx context.Context, root core.Object) ([]core.Object, error) {
	var out []core.Object
	var walk func(parent core.Object) error
	walk = func(parent core.Object) error {
		children, err := s.objects.ListChildren(ctx, parent.ID)
		if err != nil {
			return err
		}
		for i := range children {
			if err := walk(children[i]); err != nil {
				return err
			}
		}
		out = append(out, parent)
		return nil
	}
	if err := walk(root); err != nil {
		return nil, err
	}
	return out, nil
}

// Copy duplicates an object (including the whole subtree below a
// folder) under targetParentID (nil = root). The copy keeps the
// source working-state data; a published source is republished, an
// unpublished one stays a draft. Folder copies recurse. Key
// collisions get a numeric suffix. Inheriting sources are refused:
// a copy cannot guess which parent it should inherit from, and the
// regular write paths reject inherited objects anyway.
func (s *ObjectService) Copy(ctx context.Context, access core.UserAccess, userID, sourceID int64, targetParentID *int64) (core.Object, error) {
	source, err := s.objects.Get(ctx, sourceID)
	if err != nil {
		return core.Object{}, err
	}
	if source == nil {
		return core.Object{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementObject, source.Path, core.RightView); err != nil {
		return core.Object{}, err
	}
	if err := requireSupportedObjectWrite(source); err != nil {
		return core.Object{}, err
	}
	if targetParentID != nil {
		parent, err := s.objects.Get(ctx, *targetParentID)
		if err != nil {
			return core.Object{}, err
		}
		if parent == nil {
			return core.Object{}, core.ErrNotFound
		}
		if parent.Type != core.ObjectTypeFolder {
			return core.Object{}, fmt.Errorf("%w: Target is not suitable for this action", core.ErrConflict)
		}
		if parent.ID == source.ID || strings.HasPrefix(parent.Path+"/", source.Path+"/") {
			return core.Object{}, fmt.Errorf("%w: Target is within its own subtree", core.ErrConflict)
		}
	}
	subtree, err := s.objectSubtree(ctx, *source)
	if err != nil {
		return core.Object{}, err
	}
	// Subtree is deepest-first; the root is last and starts the copy.
	copied := make(map[int64]int64, len(subtree))
	var rootCopy core.Object
	for i := len(subtree) - 1; i >= 0; i-- {
		node := subtree[i]
		if err := requireRight(access, core.ElementObject, node.Path, core.RightView); err != nil {
			return core.Object{}, err
		}
		if err := requireSupportedObjectWrite(&node); err != nil {
			return core.Object{}, err
		}
		parentID := targetParentID
		if node.ID != source.ID {
			newParentID := copied[*node.ParentID]
			parentID = &newParentID
		}
		key, err := s.uniqueObjectKey(ctx, parentID, node.Key)
		if err != nil {
			return core.Object{}, err
		}
		if node.Type == core.ObjectTypeFolder {
			created, err := s.CreateFolder(ctx, access, userID, parentID, key, node.SortIndex)
			if err != nil {
				return core.Object{}, err
			}
			copied[node.ID] = created.ID
			if node.ID == source.ID {
				rootCopy = created
			}
			continue
		}
		if node.ClassID == nil {
			return core.Object{}, fmt.Errorf("%w: object without class", core.ErrConflict)
		}
		class, err := s.classes.Get(ctx, *node.ClassID)
		if err != nil {
			return core.Object{}, err
		}
		if class == nil {
			return core.Object{}, fmt.Errorf("%w: class of object is gone", core.ErrNotFound)
		}
		snapshot, err := s.workingState(ctx, &node)
		if err != nil {
			return core.Object{}, err
		}
		data, ok := decodeWithNumbers(snapshot).(map[string]any)
		if !ok {
			return core.Object{}, fmt.Errorf("copy: snapshot of object %d is not an object", node.ID)
		}
		created, err := s.createObject(ctx, access, &userID, parentID, key, class.Name, data, node.SortIndex)
		if err != nil {
			return core.Object{}, err
		}
		if node.Published {
			if _, err := s.Publish(ctx, access, userID, created.ID, 1); err != nil {
				return core.Object{}, err
			}
		}
		copied[node.ID] = created.ID
		if node.ID == source.ID {
			rootCopy = created
		}
	}
	final, err := s.objects.Get(ctx, rootCopy.ID)
	if err != nil || final == nil {
		return rootCopy, err
	}
	return *final, nil
}

// uniqueObjectKey returns key, or key-2, key-3 ... while a sibling
// already uses it.
func (s *ObjectService) uniqueObjectKey(ctx context.Context, parentID *int64, key string) (string, error) {
	for suffix := 1; ; suffix++ {
		candidate := key
		if suffix > 1 {
			candidate = fmt.Sprintf("%s-%d", key, suffix)
		}
		if err := validateKey(candidate); err != nil {
			return "", err
		}
		count, err := s.objects.CountObjectKey(ctx, parentID, candidate)
		if err != nil {
			return "", err
		}
		if count == 0 {
			return candidate, nil
		}
		if suffix > 100 {
			return "", fmt.Errorf("%w: no free key under %s", core.ErrConflict, key)
		}
	}
}

func (s *ObjectService) buildPath(ctx context.Context, parentID *int64, key string) (string, *core.Object, error) {
	if parentID == nil {
		return "/" + key, nil, nil
	}
	parent, err := s.objects.Get(ctx, *parentID)
	if err != nil {
		return "", nil, err
	}
	if parent == nil {
		return "", nil, core.ErrNotFound
	}
	return parent.Path + "/" + key, parent, nil
}

// parentPathOf maps the parent object of a create call to the path the
// can_create right is checked against; the root is "/".
func parentPathOf(parent *core.Object) string {
	if parent == nil {
		return "/"
	}
	return parent.Path
}

func validateKey(key string) error {
	if key == "" || len(key) > 255 {
		return fmt.Errorf("%w: object key must be 1 to 255 characters", core.ErrConflict)
	}
	if key == "." || key == ".." {
		return fmt.Errorf("%w: object key must not be '.' or '..'", core.ErrConflict)
	}
	for i := 0; i < len(key); i++ {
		if key[i] == '/' {
			return fmt.Errorf("%w: object key must not contain '/'", core.ErrConflict)
		}
	}
	return nil
}

func containsString(list []string, needle string) bool {
	for _, item := range list {
		if item == needle {
			return true
		}
	}
	return false
}
