package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/core/fields"
	"github.com/tonkago/tonkago/internal/core/versioning"
	"github.com/tonkago/tonkago/internal/store/sqlc"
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
		if mapError(err) == core.ErrNotFound {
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
		if mapError(err) == core.ErrNotFound {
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
		if mapError(err) == core.ErrNotFound {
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
	rows, err := r.queries.SearchObjectClasses(ctx, "%"+term+"%")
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

	row, err := queries.InsertObject(ctx, sqlc.InsertObjectParams{
		ParentID:  object.ParentID,
		Key:       object.Key,
		Path:      object.Path,
		Type:      object.Type,
		ClassID:   object.ClassID,
		Published: object.Published,
		Data:      object.Data,
		SortIndex: int32(object.SortIndex),
		CreatedBy: object.CreatedBy,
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

	if err := tx.Commit(ctx); err != nil {
		return core.Object{}, mapError(err)
	}
	return mapObject(row), nil
}

// GetByPath returns nil when no object sits at that path.
func (r *Objects) GetByPath(ctx context.Context, path string) (*core.Object, error) {
	row, err := r.queries.GetObjectByPath(ctx, path)
	if err != nil {
		if mapError(err) == core.ErrNotFound {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapObject(row)
	return &mapped, nil
}

// Get returns nil when no object has that id.
func (r *Objects) Get(ctx context.Context, id int64) (*core.Object, error) {
	row, err := r.queries.GetObjectByID(ctx, id)
	if err != nil {
		if mapError(err) == core.ErrNotFound {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapObject(row)
	return &mapped, nil
}

// ListChildren returns the children of a parent ordered by sort index and
// key.
func (r *Objects) ListChildren(ctx context.Context, parentID int64) ([]core.Object, error) {
	rows, err := r.queries.ListObjectChildren(ctx, &parentID)
	if err != nil {
		return nil, mapError(err)
	}
	return mapObjects(rows), nil
}

// ListRoots returns objects without a parent.
func (r *Objects) ListRoots(ctx context.Context) ([]core.Object, error) {
	rows, err := r.queries.ListRootObjects(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	return mapObjects(rows), nil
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

	locked, err := queries.LockObjectForUpdate(ctx, command.ObjectID)
	if err != nil {
		if mapError(err) == core.ErrNotFound {
			return core.ObjectVersionResult{}, core.ErrNotFound
		}
		return core.ObjectVersionResult{}, mapError(err)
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

	if command.Kind != versioning.KindUnpublish {
		if err := mirrorRelations(ctx, queries, core.RelationTargetObject, locked.ID, command.Relations); err != nil {
			return core.ObjectVersionResult{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return core.ObjectVersionResult{}, mapError(err)
	}
	return result, nil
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

// Rename changes the key and path of an object; children keep their
// paths (the service updates subtrees separately in a later step).
func (r *Objects) Rename(ctx context.Context, id int64, key, path string) (core.Object, error) {
	row, err := r.queries.RenameObject(ctx, sqlc.RenameObjectParams{
		ID:   id,
		Key:  key,
		Path: path,
	})
	if err != nil {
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

	if _, err := queries.MoveObject(ctx, sqlc.MoveObjectParams{
		ID:       id,
		ParentID: parentID,
		NewPath:  newPath,
	}); err != nil {
		return mapError(err)
	}
	if _, err := queries.MoveObjectSubtree(ctx, sqlc.MoveObjectSubtreeParams{
		ID:      id,
		OldPath: oldPath,
		NewPath: newPath,
	}); err != nil {
		return mapError(err)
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
// insensitive), ordered by path.
func (r *Objects) Search(ctx context.Context, term string) ([]core.Object, error) {
	rows, err := r.queries.SearchObjects(ctx, "%"+term+"%")
	if err != nil {
		return nil, mapError(err)
	}
	return mapObjects(rows), nil
}

// MigrateClassData applies field migrations to the object data of one
// class in a single transaction (ARCHITECTURE.md §7).
func (r *Objects) MigrateClassData(ctx context.Context, classID int64, operations []fields.MigrationOperation) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return mapError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := r.queries.WithTx(tx)
	defaultLanguage := ""

	for _, operation := range operations {
		var err error
		switch operation.Kind {
		case "rename":
			_, err = queries.MigrateRenameObjectField(ctx, sqlc.MigrateRenameObjectFieldParams{
				ClassID: &classID,
				OldName: operation.From,
				NewName: []string{operation.To},
			})
		case "wrap":
			_, err = queries.MigrateWrapObjectField(ctx, sqlc.MigrateWrapObjectFieldParams{
				ClassID: &classID,
				OldName: operation.From,
				NewName: []string{operation.To},
			})
		case "wrap_localized":
			_, err = queries.MigrateWrapLocalizedObjectField(ctx, sqlc.MigrateWrapLocalizedObjectFieldParams{
				ClassID:   &classID,
				FieldName: operation.From,
			})
		case "drop":
			_, err = queries.MigrateDropObjectField(ctx, sqlc.MigrateDropObjectFieldParams{
				ClassID: &classID,
				OldName: operation.From,
			})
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

	if err := tx.Commit(ctx); err != nil {
		return mapError(err)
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

func mapObject(row sqlc.Object) core.Object {
	return core.Object{
		ID:        row.ID,
		ParentID:  row.ParentID,
		Key:       row.Key,
		Path:      row.Path,
		Type:      row.Type,
		ClassID:   row.ClassID,
		Published: row.Published,
		Data:      row.Data,
		SortIndex: int(row.SortIndex),
		CreatedBy: row.CreatedBy,
		CreatedAt: row.CreatedAt.Time,
		UpdatedAt: row.UpdatedAt.Time,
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
