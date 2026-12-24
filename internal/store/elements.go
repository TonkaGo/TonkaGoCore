package store

// Element extras persistence (properties, predefined properties, tags,
// notes) shared across documents, assets and objects. The ancestor
// resolution for property inheritance reuses the tree stores' Get
// queries — one implementation for all kinds, no duplicated SQL.

import (
	"context"
	"errors"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// ElementAncestor is one ancestor element in the tree (nearest first).
type ElementAncestor = core.ElementAncestor

// ElementExtras provides the persistence for the element extras; every
// method carries the element kind (document|asset|object).
type ElementExtras struct {
	queries   *sqlc.Queries
	documents *Documents
	assets    *Assets
	objects   *Objects
}

func NewElementExtras(queries *sqlc.Queries, documents *Documents, assets *Assets, objects *Objects) *ElementExtras {
	return &ElementExtras{queries: queries, documents: documents, assets: assets, objects: objects}
}

// Ancestors returns the ancestor chain of an element, nearest first,
// bounded at 32 levels (cycle safe). The paths belong to the
// ancestors, not to the starting element. For documents the site's
// home document (the site root) is appended as the final anchor when
// it is not already in the tree chain: top-level pages of a site
// therefore inherit the root's inheritable properties (Editor
// behaviour, where the homepage carries site-wide defaults) while
// nearer ancestors still win.
func (r *ElementExtras) Ancestors(ctx context.Context, kind string, id int64) ([]ElementAncestor, error) {
	result := make([]ElementAncestor, 0, 4)
	visited := map[int64]struct{}{id: {}}
	currentID := id
	for range 32 {
		parentID, ok, err := r.parentIDOf(ctx, kind, currentID)
		if err != nil {
			return nil, err
		}
		if !ok || parentID == nil || *parentID == 0 {
			break
		}
		if _, cycle := visited[*parentID]; cycle {
			break
		}
		visited[*parentID] = struct{}{}
		path, ok, err := r.pathOf(ctx, kind, *parentID)
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		result = append(result, ElementAncestor{ID: *parentID, Path: path})
		currentID = *parentID
	}
	if kind == core.ElementKindDocument && r.documents != nil {
		if root, err := r.documents.SiteRoot(ctx, id); err == nil && root != nil {
			if _, seen := visited[root.ID]; !seen {
				result = append(result, ElementAncestor{ID: root.ID, Path: root.Path})
			}
		}
	}
	return result, nil
}

// parentIDOf loads the parent id of an element (nil when root).
func (r *ElementExtras) parentIDOf(ctx context.Context, kind string, id int64) (*int64, bool, error) {
	parentID, _, ok, err := r.elementOf(ctx, kind, id)
	return parentID, ok, err
}

// pathOf loads the path of an element.
func (r *ElementExtras) pathOf(ctx context.Context, kind string, id int64) (string, bool, error) {
	_, path, ok, err := r.elementOf(ctx, kind, id)
	return path, ok, err
}

// elementOf loads one element (parent id + path) by kind.
func (r *ElementExtras) elementOf(ctx context.Context, kind string, id int64) (*int64, string, bool, error) {
	switch kind {
	case core.ElementKindDocument:
		document, err := r.documents.Get(ctx, id)
		if err != nil {
			return nil, "", false, err
		}
		if document == nil {
			return nil, "", false, nil
		}
		return document.ParentID, document.Path, true, nil
	case core.ElementKindAsset:
		asset, err := r.assets.Get(ctx, id)
		if err != nil {
			return nil, "", false, err
		}
		if asset == nil {
			return nil, "", false, nil
		}
		return asset.ParentID, asset.Path, true, nil
	case core.ElementKindObject:
		object, err := r.objects.Get(ctx, id)
		if err != nil {
			return nil, "", false, err
		}
		if object == nil {
			return nil, "", false, nil
		}
		return object.ParentID, object.Path, true, nil
	default:
		return nil, "", false, core.ErrInvalid
	}
}

// --- predefined properties ---

// ListPredefined returns all predefined properties ordered by key.
func (r *ElementExtras) ListPredefined(ctx context.Context) ([]core.PredefinedProperty, error) {
	rows, err := r.queries.ListPredefinedProperties(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	result := make([]core.PredefinedProperty, 0, len(rows))
	for _, row := range rows {
		result = append(result, mapPredefined(row))
	}
	return result, nil
}

// GetPredefined returns nil when the definition does not exist.
func (r *ElementExtras) GetPredefined(ctx context.Context, id int64) (*core.PredefinedProperty, error) {
	row, err := r.queries.GetPredefinedProperty(ctx, id)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapPredefined(row)
	return &mapped, nil
}

// InsertPredefined stores a definition; ConflictError on a duplicate
// key+type combination.
func (r *ElementExtras) InsertPredefined(ctx context.Context, definition core.PredefinedProperty) (core.PredefinedProperty, error) {
	row, err := r.queries.InsertPredefinedProperty(ctx, sqlc.InsertPredefinedPropertyParams{
		Name:         definition.Name,
		Key:          definition.Key,
		Type:         definition.Type,
		Data:         definition.Data,
		Description:  definition.Description,
		Inheritable:  definition.Inheritable,
		ElementTypes: definition.ElementTypes,
	})
	if err != nil {
		return core.PredefinedProperty{}, mapError(err)
	}
	return mapPredefined(row), nil
}

// UpdatePredefined replaces a definition; ErrNotFound when missing.
func (r *ElementExtras) UpdatePredefined(ctx context.Context, definition core.PredefinedProperty) (core.PredefinedProperty, error) {
	row, err := r.queries.UpdatePredefinedProperty(ctx, sqlc.UpdatePredefinedPropertyParams{
		ID:           definition.ID,
		Name:         definition.Name,
		Key:          definition.Key,
		Type:         definition.Type,
		Data:         definition.Data,
		Description:  definition.Description,
		Inheritable:  definition.Inheritable,
		ElementTypes: definition.ElementTypes,
	})
	if err != nil {
		return core.PredefinedProperty{}, mapError(err)
	}
	return mapPredefined(row), nil
}

// DeletePredefined removes a definition; ErrNotFound when missing.
func (r *ElementExtras) DeletePredefined(ctx context.Context, id int64) error {
	affected, err := r.queries.DeletePredefinedProperty(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

func mapPredefined(row sqlc.PredefinedProperty) core.PredefinedProperty {
	return core.PredefinedProperty{
		ID:           row.ID,
		Name:         row.Name,
		Key:          row.Key,
		Type:         row.Type,
		Data:         row.Data,
		Description:  row.Description,
		Inheritable:  row.Inheritable,
		ElementTypes: row.ElementTypes,
		CreatedAt:    row.CreatedAt.Time,
		UpdatedAt:    row.UpdatedAt.Time,
	}
}

// --- element properties ---

// ListOwnProperties returns the properties stored directly on the
// element (no inheritance resolution).
func (r *ElementExtras) ListOwnProperties(ctx context.Context, kind string, id int64) ([]core.ElementProperty, error) {
	PageDependsOn(ctx, "property:"+kind, id)
	rows, err := r.queries.ListElementProperties(ctx, sqlc.ListElementPropertiesParams{
		ElementKind: kind,
		ElementID:   id,
	})
	if err != nil {
		return nil, mapError(err)
	}
	result := make([]core.ElementProperty, 0, len(rows))
	for _, row := range rows {
		result = append(result, core.ElementProperty{
			Key:         row.Key,
			Type:        row.Type,
			Data:        row.Data,
			Inheritable: row.Inheritable,
		})
	}
	return result, nil
}

// UpsertProperty stores one property on the element.
func (r *ElementExtras) UpsertProperty(ctx context.Context, kind string, id int64, property core.ElementProperty) error {
	_, err := r.queries.UpsertElementProperty(ctx, sqlc.UpsertElementPropertyParams{
		ElementKind: kind,
		ElementID:   id,
		Key:         property.Key,
		Type:        property.Type,
		Data:        property.Data,
		Inheritable: property.Inheritable,
	})
	return mapError(err)
}

// DeleteProperty removes one own property.
func (r *ElementExtras) DeleteProperty(ctx context.Context, kind string, id int64, key string) error {
	affected, err := r.queries.DeleteElementProperty(ctx, sqlc.DeleteElementPropertyParams{
		ElementKind: kind,
		ElementID:   id,
		Key:         key,
	})
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// --- tags ---

// ListTags returns all tags (flat; the tree is built in the studio).
func (r *ElementExtras) ListTags(ctx context.Context) ([]core.Tag, error) {
	rows, err := r.queries.ListTags(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	result := make([]core.Tag, 0, len(rows))
	for _, row := range rows {
		result = append(result, mapTag(row))
	}
	return result, nil
}

// GetTag returns nil when the tag does not exist.
func (r *ElementExtras) GetTag(ctx context.Context, id int64) (*core.Tag, error) {
	row, err := r.queries.GetTag(ctx, id)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapTag(row)
	return &mapped, nil
}

// InsertTag stores a tag.
func (r *ElementExtras) InsertTag(ctx context.Context, tag core.NewTag) (core.Tag, error) {
	row, err := r.queries.InsertTag(ctx, sqlc.InsertTagParams{Name: tag.Name, ParentID: tag.ParentID})
	if err != nil {
		return core.Tag{}, mapError(err)
	}
	return mapTag(row), nil
}

// UpdateTag renames/moves a tag; ErrNotFound when missing.
func (r *ElementExtras) UpdateTag(ctx context.Context, id int64, tag core.NewTag) (core.Tag, error) {
	row, err := r.queries.UpdateTag(ctx, sqlc.UpdateTagParams{ID: id, Name: tag.Name, ParentID: tag.ParentID})
	if err != nil {
		return core.Tag{}, mapError(err)
	}
	return mapTag(row), nil
}

// DeleteTag removes a tag (assignments cascade); ErrNotFound when
// missing.
func (r *ElementExtras) DeleteTag(ctx context.Context, id int64) error {
	affected, err := r.queries.DeleteTag(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// ListElementTags returns the tags assigned to an element.
// ElementDescendants returns every descendant element id below
// parentID (direct children first, then deeper), for tag
// propagation ("Tags auf Kinder anwenden").
func (r *ElementExtras) ElementDescendants(ctx context.Context, kind string, parentID int64) ([]core.ElementDescendant, error) {
	var descendants []core.ElementDescendant
	queue := []int64{parentID}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		children, err := r.listChildIDs(ctx, kind, current)
		if err != nil {
			return nil, err
		}
		descendants = append(descendants, children...)
		for _, child := range children {
			queue = append(queue, child.ID)
		}
	}
	return descendants, nil
}

func (r *ElementExtras) listChildIDs(ctx context.Context, kind string, parentID int64) ([]core.ElementDescendant, error) {
	switch kind {
	case core.ElementKindDocument:
		rows, err := r.documents.ListChildren(ctx, parentID)
		if err != nil {
			return nil, err
		}
		descendants := make([]core.ElementDescendant, 0, len(rows))
		for _, row := range rows {
			descendants = append(descendants, core.ElementDescendant{ID: row.ID, Path: row.Path})
		}
		return descendants, nil
	case core.ElementKindAsset:
		rows, err := r.assets.ListChildren(ctx, parentID)
		if err != nil {
			return nil, err
		}
		descendants := make([]core.ElementDescendant, 0, len(rows))
		for _, row := range rows {
			descendants = append(descendants, core.ElementDescendant{ID: row.ID, Path: row.Path})
		}
		return descendants, nil
	case core.ElementKindObject:
		rows, err := r.objects.ListChildren(ctx, parentID)
		if err != nil {
			return nil, err
		}
		descendants := make([]core.ElementDescendant, 0, len(rows))
		for _, row := range rows {
			descendants = append(descendants, core.ElementDescendant{ID: row.ID, Path: row.Path})
		}
		return descendants, nil
	default:
		return nil, core.ErrInvalid
	}
}

func (r *ElementExtras) ListElementTags(ctx context.Context, kind string, id int64) ([]core.Tag, error) {
	rows, err := r.queries.ListElementTagIDs(ctx, sqlc.ListElementTagIDsParams{
		ElementKind: kind,
		ElementID:   id,
	})
	if err != nil {
		return nil, mapError(err)
	}
	result := make([]core.Tag, 0, len(rows))
	for _, row := range rows {
		result = append(result, mapTag(row))
	}
	return result, nil
}

// AssignTag links a tag to an element.
func (r *ElementExtras) AssignTag(ctx context.Context, kind string, id int64, tagID int64) error {
	return mapError(r.queries.AssignElementTag(ctx, sqlc.AssignElementTagParams{
		ElementKind: kind,
		ElementID:   id,
		TagID:       tagID,
	}))
}

// UnassignTag removes the link; ErrNotFound when it does not exist.
func (r *ElementExtras) UnassignTag(ctx context.Context, kind string, id int64, tagID int64) error {
	affected, err := r.queries.UnassignElementTag(ctx, sqlc.UnassignElementTagParams{
		ElementKind: kind,
		ElementID:   id,
		TagID:       tagID,
	})
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

func mapTag(row sqlc.Tag) core.Tag {
	return core.Tag{
		ID:        row.ID,
		Name:      row.Name,
		ParentID:  row.ParentID,
		CreatedAt: row.CreatedAt.Time,
	}
}

// --- notes ---

// ListElementNotes returns the notes of an element, newest first, with
// the author username resolved.
func (r *ElementExtras) ListElementNotes(ctx context.Context, kind string, id int64) ([]core.ElementNote, error) {
	rows, err := r.queries.ListElementNotes(ctx, sqlc.ListElementNotesParams{
		ElementKind: kind,
		ElementID:   id,
	})
	if err != nil {
		return nil, mapError(err)
	}
	result := make([]core.ElementNote, 0, len(rows))
	for _, row := range rows {
		result = append(result, core.ElementNote{
			ID:          row.ID,
			ElementKind: row.ElementKind,
			ElementID:   row.ElementID,
			Type:        row.Type,
			Title:       row.Title,
			Description: row.Description,
			Username:    derefString(row.Username),
			CreatedAt:   row.CreatedAt.Time,
		})
	}
	return result, nil
}

// ListRecentNotes returns the newest notes of all elements (author
// resolved), at most limit.
func (r *ElementExtras) ListRecentNotes(ctx context.Context, limit int) ([]core.ElementNote, error) {
	rows, err := r.queries.ListRecentElementNotes(ctx, int32(limit))
	if err != nil {
		return nil, mapError(err)
	}
	result := make([]core.ElementNote, 0, len(rows))
	for _, row := range rows {
		result = append(result, core.ElementNote{
			ID:          row.ID,
			ElementKind: row.ElementKind,
			ElementID:   row.ElementID,
			Type:        row.Type,
			Title:       row.Title,
			Description: row.Description,
			Username:    derefString(row.Username),
			CreatedAt:   row.CreatedAt.Time,
		})
	}
	return result, nil
}

// InsertNote stores a note; the userID is optional (system events).
func (r *ElementExtras) InsertNote(ctx context.Context, kind string, id int64, note core.NewElementNote, userID *int64) (core.ElementNote, error) {
	row, err := r.queries.InsertElementNote(ctx, sqlc.InsertElementNoteParams{
		ElementKind: kind,
		ElementID:   id,
		Type:        note.Type,
		Title:       note.Title,
		Description: note.Description,
		UserID:      userID,
	})
	if err != nil {
		return core.ElementNote{}, mapError(err)
	}
	notes, err := r.ListElementNotes(ctx, kind, id)
	if err != nil {
		return core.ElementNote{}, mapError(err)
	}
	for _, candidate := range notes {
		if candidate.ID == row.ID {
			return candidate, nil
		}
	}
	return core.ElementNote{ID: row.ID, ElementKind: kind, ElementID: id, Type: row.Type, Title: row.Title, Description: row.Description, CreatedAt: row.CreatedAt.Time}, nil
}

// DeleteNote removes one note of the given element; ErrNotFound
// when missing (the element scope binds the rights check).
func (r *ElementExtras) DeleteNote(ctx context.Context, kind string, id int64, noteID int64) error {
	affected, err := r.queries.DeleteElementNote(ctx, sqlc.DeleteElementNoteParams{ID: noteID, ElementKind: kind, ElementID: id})
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// CleanupElement removes all extras rows of a deleted element.
func (r *ElementExtras) CleanupElement(ctx context.Context, kind string, id int64) error {
	if _, err := r.queries.CleanupElementExtras(ctx, sqlc.CleanupElementExtrasParams{
		ElementKind: kind,
		ElementID:   id,
	}); err != nil {
		return mapError(err)
	}
	if _, err := r.queries.CleanupElementTagAssignments(ctx, sqlc.CleanupElementTagAssignmentsParams{
		ElementKind: kind,
		ElementID:   id,
	}); err != nil {
		return mapError(err)
	}
	if _, err := r.queries.CleanupElementNotes(ctx, sqlc.CleanupElementNotesParams{
		ElementKind: kind,
		ElementID:   id,
	}); err != nil {
		return mapError(err)
	}
	return nil
}
