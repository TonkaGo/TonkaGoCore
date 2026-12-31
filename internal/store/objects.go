package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// ObjectClasses provides class definition persistence.
type ObjectClasses struct {
	queries *sqlc.Queries
}

func NewObjectClasses(queries *sqlc.Queries) *ObjectClasses {
	return &ObjectClasses{queries: queries}
}

// Create stores a new class; ConflictError on a duplicate name or key.
func (r *ObjectClasses) Create(ctx context.Context, class core.NewObjectClass) (core.ObjectClass, error) {
	row, err := r.queries.CreateObjectClass(ctx, sqlc.CreateObjectClassParams{
		Key:        class.Key,
		Name:       class.Name,
		GroupName:  class.GroupName,
		Icon:       class.Icon,
		Definition: class.Definition,
	})
	if err != nil {
		return core.ObjectClass{}, mapError(err)
	}
	return mapObjectClass(row), nil
}

// GetByName returns nil when no class has that name.
func (r *ObjectClasses) GetByName(ctx context.Context, name string) (*core.ObjectClass, error) {
	row, err := r.queries.GetObjectClassByName(ctx, name)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapObjectClass(row)
	return &mapped, nil
}

// GetByKey returns nil when no class has that key.
func (r *ObjectClasses) GetByKey(ctx context.Context, key string) (*core.ObjectClass, error) {
	row, err := r.queries.GetObjectClassByKey(ctx, key)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapObjectClass(row)
	return &mapped, nil
}

// Get returns nil when no class has that id.
func (r *ObjectClasses) Get(ctx context.Context, id int64) (*core.ObjectClass, error) {
	row, err := r.queries.GetObjectClass(ctx, id)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapObjectClass(row)
	return &mapped, nil
}

// List returns all classes ordered by name.
func (r *ObjectClasses) List(ctx context.Context) ([]core.ObjectClass, error) {
	rows, err := r.queries.ListObjectClasses(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	classes := make([]core.ObjectClass, 0, len(rows))
	for _, row := range rows {
		classes = append(classes, mapObjectClass(row))
	}
	return classes, nil
}

// Search returns classes whose name contains the term (case insensitive).
func (r *ObjectClasses) Search(ctx context.Context, term string) ([]core.ObjectClass, error) {
	rows, err := r.queries.SearchObjectClasses(ctx, "%"+likeEscape(term)+"%")
	if err != nil {
		return nil, mapError(err)
	}
	classes := make([]core.ObjectClass, 0, len(rows))
	for _, row := range rows {
		classes = append(classes, mapObjectClass(row))
	}
	return classes, nil
}

// Update replaces the definition of a class.
func (r *ObjectClasses) Update(ctx context.Context, id int64, definition json.RawMessage) (core.ObjectClass, error) {
	row, err := r.queries.UpdateObjectClass(ctx, sqlc.UpdateObjectClassParams{
		ID:         id,
		Definition: definition,
	})
	if err != nil {
		return core.ObjectClass{}, mapError(err)
	}
	return mapObjectClass(row), nil
}

// UpdateIcon sets the display icon of a class.
func (r *ObjectClasses) UpdateIcon(ctx context.Context, id int64, icon string) (core.ObjectClass, error) {
	row, err := r.queries.UpdateClassIcon(ctx, sqlc.UpdateClassIconParams{
		ID:   id,
		Icon: icon,
	})
	if err != nil {
		return core.ObjectClass{}, mapError(err)
	}
	return mapObjectClass(row), nil
}

// Delete removes a class; ErrNotFound when it does not exist. Deleting a
// class that still has objects is refused with core.ErrConflict.
func (r *ObjectClasses) Delete(ctx context.Context, id int64) error {
	used, err := r.queries.CountObjectsOfClass(ctx, &id)
	if err != nil {
		return mapError(err)
	}
	if used > 0 {
		return core.ErrConflict
	}
	affected, err := r.queries.DeleteObjectClass(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

func mapObjectClass(row sqlc.ObjectClass) core.ObjectClass {
	return core.ObjectClass{
		ID:         row.ID,
		Key:        row.Key,
		Name:       row.Name,
		GroupName:  row.GroupName,
		Icon:       row.Icon,
		Definition: row.Definition,
		CreatedAt:  row.CreatedAt.Time,
		UpdatedAt:  row.UpdatedAt.Time,
	}
}

// Objects provides object tree persistence. Multi-statement writes
// (create, versioned saves) run in one transaction so version numbers,
// content and relations stay consistent.
type Objects struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
}

func NewObjects(pool *pgxpool.Pool, queries *sqlc.Queries) *Objects {
	return &Objects{pool: pool, queries: queries}
}

// Create inserts an object with its first version and mirrors relations,
// all in one transaction. The caller supplies the computed path and the
// validated, hashed data.
func (r *Objects) Create(ctx context.Context, object core.Object, firstVersion core.ObjectVersionCommand) (core.Object, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return core.Object{}, mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)

	if err := lockObjectRelationTargets(ctx, queries, firstVersion); err != nil {
		return core.Object{}, err
	}

	if object.InheritParent && firstVersion.Kind != "" {
		if object.ParentID == nil || len(firstVersion.InheritanceExpected) == 0 {
			return core.Object{}, fmt.Errorf("%w: inheritance precondition required", core.ErrConflict)
		}
		if err := lockAndCheckInheritance(ctx, queries, *object.ParentID, firstVersion.InheritanceExpected); err != nil {
			return core.Object{}, err
		}
		parent := firstVersion.InheritanceExpected[0].Object
		if parent.Type != core.ObjectTypeObject || parent.ClassID == nil || object.ClassID == nil || *parent.ClassID != *object.ClassID {
			return core.Object{}, fmt.Errorf("%w: invalid inheritance parent", core.ErrConflict)
		}
		working := make(map[int64][]core.Relation, len(firstVersion.InheritanceWorking))
		for _, snapshot := range firstVersion.InheritanceWorking {
			if _, duplicate := working[snapshot.ObjectID]; duplicate {
				return core.Object{}, fmt.Errorf("%w: duplicate working relation snapshot", core.ErrConflict)
			}
			working[snapshot.ObjectID] = snapshot.Relations
		}
		live := make(map[int64][]core.Relation, len(firstVersion.InheritanceLive))
		for _, snapshot := range firstVersion.InheritanceLive {
			if _, duplicate := live[snapshot.ObjectID]; duplicate {
				return core.Object{}, fmt.Errorf("%w: duplicate live relation snapshot", core.ErrConflict)
			}
			live[snapshot.ObjectID] = snapshot.Relations
		}
		for _, snapshot := range firstVersion.InheritanceExpected {
			workingRelations, found := working[snapshot.Object.ID]
			if !found {
				return core.Object{}, fmt.Errorf("%w: incomplete working relation snapshots", core.ErrConflict)
			}
			if err := mirrorRelations(ctx, queries, core.RelationTargetObject, snapshot.Object.ID, workingRelations); err != nil {
				return core.Object{}, err
			}
			delete(working, snapshot.Object.ID)
			relations, found := live[snapshot.Object.ID]
			if snapshot.Object.Published != found {
				return core.Object{}, fmt.Errorf("%w: incomplete live relation snapshots", core.ErrConflict)
			}
			if found {
				if err := mirrorObjectLiveRelations(ctx, queries, snapshot.Object.ID, relations); err != nil {
					return core.Object{}, err
				}
				delete(live, snapshot.Object.ID)
			} else if err := queries.DeleteObjectLiveRelations(ctx, snapshot.Object.ID); err != nil {
				return core.Object{}, mapError(err)
			}
		}
		if len(live) != 0 || len(working) != 0 {
			return core.Object{}, fmt.Errorf("%w: unexpected relation snapshot", core.ErrConflict)
		}
	}

	row, err := insertObject(ctx, queries, sqlc.InsertObjectParams{
		ParentID:      object.ParentID,
		Key:           object.Key,
		Path:          object.Path,
		Type:          object.Type,
		ClassID:       object.ClassID,
		InheritParent: object.InheritParent,
		Published:     object.Published,
		Data:          object.Data,
		SortIndex:     int32(object.SortIndex),
		CreatedBy:     object.CreatedBy,
	})
	if err != nil {
		return core.Object{}, mapError(err)
	}

	firstVersion.ObjectID = row.ID
	firstVersion.BaseVersion = -1
	if firstVersion.Version == 0 {
		firstVersion.Version = 1
	}
	// Folders carry no version history and no relations (§5.7).
	if firstVersion.Kind != "" {
		if err := insertVersionCommand(ctx, queries, firstVersion); err != nil {
			return core.Object{}, err
		}
	}
	if err := mirrorRelations(ctx, queries, core.RelationTargetObject, row.ID, firstVersion.Relations); err != nil {
		return core.Object{}, err
	}
	if object.Published && firstVersion.Kind != "" {
		if err := mirrorObjectLiveRelations(ctx, queries, row.ID, firstVersion.Relations); err != nil {
			return core.Object{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return core.Object{}, mapError(err)
	}
	return mapObject(row), nil
}

// GetByPath returns nil when no object sits at that path.
func (r *Objects) GetByPath(ctx context.Context, path string) (*core.Object, error) {
	PageDependsOn(ctx, "objects")
	row, err := r.queries.GetObjectByPath(ctx, path)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapObject(row)
	return &mapped, nil
}

// Get returns nil when no object has that id.
func (r *Objects) Get(ctx context.Context, id int64) (*core.Object, error) {
	PageDependsOn(ctx, "objects", id)
	row, err := r.queries.GetObjectByID(ctx, id)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapObject(row)
	return &mapped, nil
}

// InheritanceChain reads all ancestors and their latest saved snapshots in a
// single statement, so every node reflects the same database snapshot.
func (r *Objects) InheritanceChain(ctx context.Context, id int64) ([]core.ObjectInheritanceSnapshot, error) {
	rows, err := r.queries.GetObjectInheritanceChain(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("load object inheritance chain: %w", err)
	}
	result := make([]core.ObjectInheritanceSnapshot, 0, len(rows))
	for _, row := range rows {
		result = append(result, mapInheritanceSnapshot(row))
	}
	return result, nil
}

func mapInheritanceSnapshot(row sqlc.GetObjectInheritanceChainRow) core.ObjectInheritanceSnapshot {
	object := mapObject(row.Object)
	object.Locked = row.Object.Locked
	return core.ObjectInheritanceSnapshot{
		Object:          object,
		WorkingSnapshot: row.WorkingSnapshot,
		WorkingVersion:  int(row.WorkingVersion),
		ClassDefinition: row.ClassDefinition,
		ClassKey:        row.ClassKey,
		ClassName:       row.ClassName,
	}
}

func lockAndCheckInheritance(ctx context.Context, queries *sqlc.Queries, objectID int64, expected []core.ObjectInheritanceSnapshot) error {
	if len(expected) == 0 || expected[0].Object.ID != objectID {
		return fmt.Errorf("%w: invalid inheritance precondition", core.ErrConflict)
	}
	objectIDs := make([]int64, 0, len(expected))
	classIDs := make([]int64, 0, len(expected))
	objects := make(map[int64]bool, len(expected))
	classes := make(map[int64]bool, len(expected))
	for _, node := range expected {
		if objects[node.Object.ID] || node.Object.ClassID == nil {
			return fmt.Errorf("%w: invalid inheritance chain", core.ErrConflict)
		}
		objects[node.Object.ID] = true
		objectIDs = append(objectIDs, node.Object.ID)
		if !classes[*node.Object.ClassID] {
			classes[*node.Object.ClassID] = true
			classIDs = append(classIDs, *node.Object.ClassID)
		}
	}
	lockedClasses, err := queries.LockInheritanceClasses(ctx, classIDs)
	if err != nil {
		return fmt.Errorf("lock inheritance classes: %w", err)
	}
	lockedObjects, err := queries.LockInheritanceObjects(ctx, objectIDs)
	if err != nil {
		return fmt.Errorf("lock inheritance objects: %w", err)
	}
	if len(lockedClasses) != len(classIDs) || len(lockedObjects) != len(objectIDs) {
		return fmt.Errorf("%w: inheritance chain changed", core.ErrConflict)
	}
	current, err := queries.GetObjectInheritanceChain(ctx, objectID)
	if err != nil {
		return fmt.Errorf("reload inheritance chain: %w", err)
	}
	if len(current) != len(expected) {
		return fmt.Errorf("%w: inheritance chain changed", core.ErrConflict)
	}
	for i, row := range current {
		if row.Cycle || !reflect.DeepEqual(mapInheritanceSnapshot(row), expected[i]) {
			return fmt.Errorf("%w: inheritance chain changed", core.ErrConflict)
		}
	}
	return nil
}

// ListChildren returns the children of a parent ordered by sort index and
// key.
func (r *Objects) ListChildren(ctx context.Context, parentID int64) ([]core.Object, error) {
	PageDependsOn(ctx, "objects")
	rows, err := r.queries.ListObjectChildren(ctx, &parentID)
	if err != nil {
		return nil, mapError(err)
	}
	objects := make([]core.Object, len(rows))
	for i := range rows {
		objects[i] = mapObject(rows[i].Object)
		objects[i].ChildCount = int(rows[i].ChildCount)
		objects[i].TreeClassName = rows[i].ClassName
		objects[i].TreeClassKey = rows[i].ClassKey
	}
	return objects, nil
}

// ListRoots returns objects without a parent, with their child counts.
func (r *Objects) ListRoots(ctx context.Context) ([]core.Object, error) {
	rows, err := r.queries.ListRootObjects(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	objects := make([]core.Object, len(rows))
	for i := range rows {
		objects[i] = mapObject(rows[i].Object)
		objects[i].ChildCount = int(rows[i].ChildCount)
		objects[i].TreeClassName = rows[i].ClassName
		objects[i].TreeClassKey = rows[i].ClassKey
	}
	return objects, nil
}

// CountChildren reports how many children an object has.
func (r *Objects) CountChildren(ctx context.Context, id int64) (int, error) {
	count, err := r.queries.CountObjectChildren(ctx, &id)
	if err != nil {
		return 0, mapError(err)
	}
	return int(count), nil
}

// CountObjectKey reports objects with a given key among the parent's
// children; parentID nil counts root objects.
func (r *Objects) CountObjectKey(ctx context.Context, parentID *int64, key string) (int, error) {
	count, err := r.queries.CountObjectKey(ctx, sqlc.CountObjectKeyParams{
		ParentID: parentID,
		Key:      key,
	})
	if err != nil {
		return 0, mapError(err)
	}
	return int(count), nil
}

// SaveVersion applies a versioned change in one transaction: it locks the
// object row, checks optimistic concurrency, allocates the next version
// number, honours the no-duplicate rule for save versions, writes the
// version row, updates the live columns and mirrors relations.
func (r *Objects) SaveVersion(ctx context.Context, command core.ObjectVersionCommand) (core.ObjectVersionResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return core.ObjectVersionResult{}, mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)

	if err := lockObjectRelationTargets(ctx, queries, command); err != nil {
		return core.ObjectVersionResult{}, err
	}

	if len(command.InheritanceExpected) > 0 {
		if err := lockAndCheckInheritance(ctx, queries, command.ObjectID, command.InheritanceExpected); err != nil {
			return core.ObjectVersionResult{}, err
		}
	}
	locked, err := queries.LockObjectForUpdate(ctx, command.ObjectID)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return core.ObjectVersionResult{}, core.ErrNotFound
		}
		return core.ObjectVersionResult{}, mapError(err)
	}
	if locked.InheritParent && len(command.InheritanceExpected) == 0 {
		return core.ObjectVersionResult{}, fmt.Errorf("%w: inheritance precondition required", core.ErrConflict)
	}

	latest, err := latestVersionNumber(ctx, queries, locked.ID)
	if err != nil {
		return core.ObjectVersionResult{}, err
	}
	if command.BaseVersion >= 0 && latest > command.BaseVersion {
		return core.ObjectVersionResult{}, core.ErrConflict
	}

	// No-duplicate rule: a save whose content equals the latest version
	// writes no new version row (rule 4); publish and unpublish always
	// document the status change.
	skipped := false
	if command.Kind == versioning.KindSave && latest > 0 {
		latestVersion, err := queries.GetLatestVersion(ctx, sqlc.GetLatestVersionParams{
			ElementType: "object",
			ElementID:   locked.ID,
		})
		if err != nil {
			return core.ObjectVersionResult{}, mapError(err)
		}
		if latestVersion.ContentHash == command.ContentHash {
			skipped = true
		}
	}

	result := core.ObjectVersionResult{Version: latest, SkippedDuplicate: skipped}
	if !skipped {
		command.Version = latest + 1
		if err := insertVersionCommand(ctx, queries, command); err != nil {
			return core.ObjectVersionResult{}, err
		}
		result.Version = command.Version
	}

	// Live columns: publish writes the snapshot, unpublish takes the
	// element offline, and a save only touches an element that was never
	// published (nothing public gets overwritten, rule 2).
	switch {
	case command.Kind == versioning.KindPublish:
		if _, err := queries.UpdateObjectContent(ctx, sqlc.UpdateObjectContentParams{
			ID:        locked.ID,
			Data:      command.Data,
			Published: true,
		}); err != nil {
			return core.ObjectVersionResult{}, mapError(err)
		}
	case command.Kind == versioning.KindUnpublish:
		if _, err := queries.UpdateObjectContent(ctx, sqlc.UpdateObjectContentParams{
			ID:        locked.ID,
			Data:      locked.Data,
			Published: false,
		}); err != nil {
			return core.ObjectVersionResult{}, mapError(err)
		}
	case command.Kind == versioning.KindSave && !locked.Published:
		if _, err := queries.UpdateObjectContent(ctx, sqlc.UpdateObjectContentParams{
			ID:        locked.ID,
			Data:      command.Data,
			Published: false,
		}); err != nil {
			return core.ObjectVersionResult{}, mapError(err)
		}
	}

	if command.Kind == versioning.KindUnpublish {
		hasChildren, err := queries.HasInheritedObjectChildren(ctx, &locked.ID)
		if err != nil {
			return core.ObjectVersionResult{}, mapError(err)
		}
		if locked.InheritParent || hasChildren {
			if _, err := queries.DeleteRelationsForSource(ctx, sqlc.DeleteRelationsForSourceParams{
				SourceType: core.RelationTargetObject, SourceID: locked.ID,
			}); err != nil {
				return core.ObjectVersionResult{}, mapError(err)
			}
			if err := queries.CopyObjectLiveRelationsToWorking(ctx, locked.ID); err != nil {
				return core.ObjectVersionResult{}, mapError(err)
			}
			if err := queries.DeleteObjectLiveRelations(ctx, locked.ID); err != nil {
				return core.ObjectVersionResult{}, mapError(err)
			}
		}
	} else {
		if err := mirrorRelations(ctx, queries, core.RelationTargetObject, locked.ID, command.Relations); err != nil {
			return core.ObjectVersionResult{}, err
		}
		if command.Kind == versioning.KindPublish {
			if err := mirrorObjectLiveRelations(ctx, queries, locked.ID, command.Relations); err != nil {
				return core.ObjectVersionResult{}, err
			}
		} else if command.Kind == versioning.KindSave && !locked.Published {
			if err := queries.DeleteObjectLiveRelations(ctx, locked.ID); err != nil {
				return core.ObjectVersionResult{}, mapError(err)
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return core.ObjectVersionResult{}, mapError(err)
	}
	return result, nil
}

func lockObjectRelationTargets(ctx context.Context, queries *sqlc.Queries, command core.ObjectVersionCommand) error {
	type target struct {
		kind string
		id   int64
		key  int64
	}
	unique := make(map[target]struct{})
	add := func(relations []core.Relation) error {
		for _, relation := range relations {
			switch relation.TargetType {
			case core.RelationTargetObject, core.RelationTargetAsset, core.RelationTargetDocument:
			default:
				return fmt.Errorf("%w: unknown relation target type %q", core.ErrInvalid, relation.TargetType)
			}
			if relation.TargetID <= 0 {
				return fmt.Errorf("%w: invalid relation target", core.ErrInvalid)
			}
			unique[target{kind: relation.TargetType, id: relation.TargetID, key: core.RelationTargetLockKey(relation.TargetType, relation.TargetID)}] = struct{}{}
		}
		return nil
	}
	if err := add(command.Relations); err != nil {
		return err
	}
	for _, snapshot := range command.InheritanceWorking {
		if err := add(snapshot.Relations); err != nil {
			return err
		}
	}
	for _, snapshot := range command.InheritanceLive {
		if err := add(snapshot.Relations); err != nil {
			return err
		}
	}
	targets := make([]target, 0, len(unique))
	for target := range unique {
		targets = append(targets, target)
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].key < targets[j].key })
	for _, target := range targets {
		locked, err := queries.TryLockRelationTarget(ctx, target.key)
		if err != nil {
			return fmt.Errorf("lock relation target: %w", mapError(err))
		}
		if !locked {
			return fmt.Errorf("%w: relation target %s %d is being changed", core.ErrConflict, target.kind, target.id)
		}
	}
	for _, target := range targets {
		var err error
		switch target.kind {
		case core.RelationTargetObject:
			_, err = queries.GetObjectByID(ctx, target.id)
		case core.RelationTargetAsset:
			_, err = queries.GetAssetByID(ctx, target.id)
		case core.RelationTargetDocument:
			_, err = queries.GetDocumentByID(ctx, target.id)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: relation target %s %d no longer exists", core.ErrConflict, target.kind, target.id)
		}
		if err != nil {
			return fmt.Errorf("check relation target: %w", mapError(err))
		}
	}
	return nil
}

// Delete removes an object row; ErrNotFound when it does not exist.
// Versions and drafts are deleted by the caller in the same use case.
func (r *Objects) Delete(ctx context.Context, id int64) error {
	affected, err := r.queries.DeleteObject(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// DeleteSubtree removes objects in one transaction: the relations
// mirror rows sourced by them (working and live), then the rows
// themselves. Live relations cascade on source delete; documents and
// assets stay untouched.
func (r *Objects) DeleteSubtree(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	for _, id := range ids {
		if _, err := queries.DeleteRelationsForSource(ctx, sqlc.DeleteRelationsForSourceParams{
			SourceType: core.RelationTargetObject, SourceID: id,
		}); err != nil {
			return mapError(err)
		}
		if err := queries.DeleteObjectLiveRelations(ctx, id); err != nil {
			return mapError(err)
		}
	}
	if _, err := queries.DeleteObjectsByIDs(ctx, ids); err != nil {
		return mapError(err)
	}
	return mapError(tx.Commit(ctx))
}

// likeEscape escapes the LIKE metacharacters of a value used as a
// literal prefix pattern (paths may contain % and _).
func likeEscape(value string) string {
	replacer := strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_")
	return replacer.Replace(value)
}

// Rename changes the key and path of an object and rewrites the
// subtree paths in the same transaction (ARCHITECTURE.md §5).
func (r *Objects) Rename(ctx context.Context, id int64, key, newPath, oldPath string) (core.Object, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return core.Object{}, mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)

	// Lock the row and confirm its path is still the one the service
	// authorised: a concurrent move in between would otherwise leave the
	// object under the old path (and its path-based rights) while
	// parent_id points elsewhere.
	var currentPath string
	if err := tx.QueryRow(ctx, "SELECT path FROM objects WHERE id = $1 FOR UPDATE", id).Scan(&currentPath); err != nil {
		return core.Object{}, mapError(err)
	}
	if currentPath != oldPath {
		return core.Object{}, fmt.Errorf("%w: The element has been moved in the meantime, please try again", core.ErrConflict)
	}

	row, err := queries.RenameObject(ctx, sqlc.RenameObjectParams{
		ID:   id,
		Key:  key,
		Path: newPath,
	})
	if err != nil {
		return core.Object{}, mapError(err)
	}
	if _, err := queries.RenameObjectSubtree(ctx, sqlc.RenameObjectSubtreeParams{
		OldPath:    oldPath,
		OldPattern: likeEscape(oldPath),
		NewPath:    newPath,
	}); err != nil {
		return core.Object{}, mapError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return core.Object{}, mapError(err)
	}
	return mapObject(row), nil
}

// SetLocked toggles the write protection of an object.
func (r *Objects) SetLocked(ctx context.Context, id int64, locked bool) (core.Object, error) {
	row, err := r.queries.SetObjectLocked(ctx, sqlc.SetObjectLockedParams{
		ID:     id,
		Locked: locked,
	})
	if err != nil {
		return core.Object{}, mapError(err)
	}
	return mapObject(row), nil
}

// MoveObject moves an object below a new parent and updates the subtree
// paths in the same transaction (ARCHITECTURE.md §5).
func (r *Objects) MoveObject(ctx context.Context, id int64, parentID *int64, newPath, oldPath string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	if err := lockMove(ctx, tx, "objects", id, parentID, newPath, oldPath); err != nil {
		return err
	}

	if _, err := queries.MoveObject(ctx, sqlc.MoveObjectParams{
		ID:       id,
		ParentID: parentID,
		NewPath:  newPath,
	}); err != nil {
		return mapError(err)
	}
	if _, err := queries.MoveObjectSubtree(ctx, sqlc.MoveObjectSubtreeParams{
		ID:         id,
		OldPath:    oldPath,
		OldPattern: likeEscape(oldPath),
		NewPath:    newPath,
	}); err != nil {
		return mapError(err)
	}
	return tx.Commit(ctx)
}

// Reorder writes the complete sibling order transactionally. Each object
// must remain under the same parent; nil parentID means the root level.
func (r *Objects) Reorder(ctx context.Context, parentID *int64, ids []int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	for index, id := range ids {
		affected, err := queries.ReorderObject(ctx, sqlc.ReorderObjectParams{
			ID:        id,
			SortIndex: int32(index),
			ParentID:  parentID,
		})
		if err != nil {
			return mapError(err)
		}
		if affected == 0 {
			return fmt.Errorf("%w: Object %d does not belong under this parent", core.ErrConflict, id)
		}
	}
	return tx.Commit(ctx)
}

// UpdateClassIdentity changes the display name and group of a class; the
// key stays immutable.
func (r *ObjectClasses) UpdateIdentity(ctx context.Context, id int64, name, groupName string) (core.ObjectClass, error) {
	row, err := r.queries.UpdateClassIdentity(ctx, sqlc.UpdateClassIdentityParams{
		ID:        id,
		Name:      name,
		GroupName: groupName,
	})
	if err != nil {
		return core.ObjectClass{}, mapError(err)
	}
	return mapObjectClass(row), nil
}

// SearchClassesByName finds classes by name (used by the service search).
func (r *ObjectClasses) SearchByName(ctx context.Context, term string) ([]core.ObjectClass, error) {
	return r.Search(ctx, term)
}

// Search returns objects whose key or path contains the term (case
// insensitive), ordered by path, one page at a time.
func (r *Objects) Search(ctx context.Context, term string, limit, offset int32) ([]core.Object, error) {
	rows, err := r.queries.SearchObjects(ctx, sqlc.SearchObjectsParams{
		Pattern: "%" + likeEscape(term) + "%", MaxRows: limit, RowOffset: offset,
	})
	if err != nil {
		return nil, mapError(err)
	}
	return mapObjects(rows), nil
}

// UpdateClassDefinition serializes schema changes with inherited writes and
// applies the definition and data migration in the same transaction.
func (r *Objects) UpdateClassDefinition(ctx context.Context, classID int64, expected, definition json.RawMessage, operations []fields.MigrationOperation, restrictInherited bool) (core.ObjectClass, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return core.ObjectClass{}, mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	locked, err := queries.LockClassForInheritanceUpdate(ctx, classID)
	if err != nil {
		return core.ObjectClass{}, mapError(err)
	}
	if !bytes.Equal(locked.Definition, expected) {
		return core.ObjectClass{}, fmt.Errorf("%w: The class definition has been changed in the meantime", core.ErrConflict)
	}
	if restrictInherited {
		inherited, err := queries.HasInheritedObjectsOfClass(ctx, &classID)
		if err != nil {
			return core.ObjectClass{}, mapError(err)
		}
		if inherited {
			return core.ObjectClass{}, fmt.Errorf("%w: Changing fields or turning off inheritance is not yet possible for inheriting objects", core.ErrConflict)
		}
	}
	updated, err := queries.UpdateObjectClass(ctx, sqlc.UpdateObjectClassParams{ID: classID, Definition: definition})
	if err != nil {
		return core.ObjectClass{}, mapError(err)
	}
	if err := migrateClassData(ctx, queries, classID, operations); err != nil {
		return core.ObjectClass{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return core.ObjectClass{}, mapError(err)
	}
	return mapObjectClass(updated), nil
}

func migrateClassData(ctx context.Context, queries *sqlc.Queries, classID int64, operations []fields.MigrationOperation) error {
	defaultLanguage := ""

	for _, operation := range operations {
		var err error
		switch operation.Kind {
		case "rename":
			_, err = queries.MigrateRenameObjectField(ctx, sqlc.MigrateRenameObjectFieldParams{
				ClassID: &classID,
				OldName: operation.From,
				NewName: operation.To,
			})
			if err == nil {
				_, err = queries.MigrateRenameVersionField(ctx, sqlc.MigrateRenameVersionFieldParams{
					ClassID: &classID,
					OldName: operation.From,
					NewName: operation.To,
				})
			}
		case "wrap":
			_, err = queries.MigrateWrapObjectField(ctx, sqlc.MigrateWrapObjectFieldParams{
				ClassID: &classID,
				OldName: operation.From,
				NewName: operation.To,
			})
		case "wrap_localized":
			_, err = queries.MigrateWrapLocalizedObjectField(ctx, sqlc.MigrateWrapLocalizedObjectFieldParams{
				ClassID:   &classID,
				FieldName: operation.From,
			})
		case "escape_html":
			_, err = queries.MigrateEscapeHTMLObjectField(ctx, sqlc.MigrateEscapeHTMLObjectFieldParams{
				ClassID:   &classID,
				FieldName: operation.From,
			})
		case "drop":
			_, err = queries.MigrateDropObjectField(ctx, sqlc.MigrateDropObjectFieldParams{
				ClassID: &classID,
				OldName: operation.From,
			})
			if err == nil {
				_, err = queries.MigrateDropVersionField(ctx, sqlc.MigrateDropVersionFieldParams{
					ClassID: &classID,
					OldName: operation.From,
				})
			}
		case "localize", "unlocalize":
			if defaultLanguage == "" {
				defaultLanguage, err = queries.GetDefaultLanguage(ctx)
				if err != nil {
					return fmt.Errorf("get configured default language: %w", mapError(err))
				}
			}
			if operation.Kind == "localize" {
				_, err = queries.MigrateLocalizeObjectField(ctx, sqlc.MigrateLocalizeObjectFieldParams{
					ClassID:   &classID,
					FieldName: operation.From,
					Language:  defaultLanguage,
				})
			} else {
				_, err = queries.MigrateUnlocalizeObjectField(ctx, sqlc.MigrateUnlocalizeObjectFieldParams{
					ClassID:   &classID,
					FieldName: operation.From,
					Language:  defaultLanguage,
				})
			}
		default:
			err = fmt.Errorf("unknown migration operation: %s", operation.Kind)
		}
		if err != nil {
			return mapError(err)
		}
	}

	return nil
}

func latestVersionNumber(ctx context.Context, queries *sqlc.Queries, objectID int64) (int, error) {
	number, err := queries.GetLatestVersionNumber(ctx, sqlc.GetLatestVersionNumberParams{
		ElementType: "object",
		ElementID:   objectID,
	})
	if err != nil {
		return 0, mapError(err)
	}
	return int(number), nil
}

func insertVersionCommand(ctx context.Context, queries *sqlc.Queries, command core.ObjectVersionCommand) error {
	userID := int64Ptr(command.UserID)
	var actorKind *string
	if command.SystemActor {
		if command.UserID != 0 {
			return fmt.Errorf("system object version cannot have a user")
		}
		userID = nil
		system := "system"
		actorKind = &system
	}
	_, err := queries.InsertVersion(ctx, sqlc.InsertVersionParams{
		ElementType:   "object",
		ElementID:     command.ObjectID,
		VersionNumber: int32(command.Version),
		Kind:          command.Kind,
		UserID:        userID,
		ActorKind:     actorKind,
		Note:          command.Note,
		RestoredFrom:  int32Ptr(command.RestoredFrom),
		SchemaVersion: int32(versioning.SchemaVersion),
		ContentHash:   command.ContentHash,
		Snapshot:      command.Data,
		Pinned:        false,
	})
	if err != nil {
		return mapError(err)
	}
	return nil
}

func mirrorRelations(ctx context.Context, queries *sqlc.Queries, sourceType string, sourceID int64, relations []core.Relation) error {
	if _, err := queries.DeleteRelationsForSource(ctx, sqlc.DeleteRelationsForSourceParams{
		SourceType: sourceType,
		SourceID:   sourceID,
	}); err != nil {
		return mapError(err)
	}
	for _, relation := range relations {
		if err := queries.InsertRelation(ctx, sqlc.InsertRelationParams{
			SourceType: sourceType,
			SourceID:   sourceID,
			FieldName:  relation.FieldName,
			TargetType: relation.TargetType,
			TargetID:   relation.TargetID,
			Position:   int32(relation.Position),
		}); err != nil {
			return mapError(err)
		}
	}
	return nil
}

func mirrorObjectLiveRelations(ctx context.Context, queries *sqlc.Queries, sourceID int64, relations []core.Relation) error {
	if err := queries.DeleteObjectLiveRelations(ctx, sourceID); err != nil {
		return mapError(err)
	}
	for _, relation := range relations {
		if err := queries.InsertObjectLiveRelation(ctx, sqlc.InsertObjectLiveRelationParams{
			SourceID: sourceID, FieldName: relation.FieldName, TargetType: relation.TargetType,
			TargetID: relation.TargetID, Position: int32(relation.Position),
		}); err != nil {
			return mapError(err)
		}
	}
	return nil
}

func mapObject(row sqlc.Object) core.Object {
	return core.Object{
		ID:            row.ID,
		ParentID:      row.ParentID,
		Key:           row.Key,
		Path:          row.Path,
		Type:          row.Type,
		ClassID:       row.ClassID,
		InheritParent: row.InheritParent,
		Published:     row.Published,
		Data:          row.Data,
		SortIndex:     int(row.SortIndex),
		CreatedBy:     row.CreatedBy,
		CreatedAt:     row.CreatedAt.Time,
		UpdatedAt:     row.UpdatedAt.Time,
	}
}

func mapObjects(rows []sqlc.Object) []core.Object {
	objects := make([]core.Object, 0, len(rows))
	for _, row := range rows {
		objects = append(objects, mapObject(row))
	}
	return objects
}

func int64Ptr(value int64) *int64 {
	return &value
}
