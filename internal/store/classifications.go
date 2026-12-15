package store

// Classification store persistence: groups of typed keys
// (ReferenceCMS-style classification definitions).

import (
	"context"
	"encoding/json"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store/sqlc"
)

// Classifications provides the classification store persistence.
type Classifications struct {
	queries *sqlc.Queries
}

func NewClassifications(queries *sqlc.Queries) *Classifications {
	return &Classifications{queries: queries}
}

// ListGroups returns all groups with their keys assembled.
func (r *Classifications) ListGroups(ctx context.Context) ([]core.ClassificationGroup, error) {
	groupRows, err := r.queries.ListClassificationGroups(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	keyRows, err := r.queries.ListAllClassificationKeys(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	keysByGroup := make(map[int64][]core.ClassificationKey, len(groupRows))
	for _, row := range keyRows {
		keysByGroup[row.GroupID] = append(keysByGroup[row.GroupID], mapClassificationKey(row))
	}
	result := make([]core.ClassificationGroup, 0, len(groupRows))
	for _, row := range groupRows {
		group := mapClassificationGroup(row)
		if keys, ok := keysByGroup[group.ID]; ok {
			group.Keys = keys
		}
		result = append(result, group)
	}
	return result, nil
}

// GetGroup returns one group with its keys; nil when missing.
func (r *Classifications) GetGroup(ctx context.Context, id int64) (*core.ClassificationGroup, error) {
	row, err := r.queries.GetClassificationGroup(ctx, id)
	if err != nil {
		if mapError(err) == core.ErrNotFound {
			return nil, nil
		}
		return nil, mapError(err)
	}
	group := mapClassificationGroup(row)
	keyRows, err := r.queries.ListAllClassificationKeys(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	for _, keyRow := range keyRows {
		if keyRow.GroupID == id {
			group.Keys = append(group.Keys, mapClassificationKey(keyRow))
		}
	}
	return &group, nil
}

// CreateGroup stores a new group; ErrConflict on a duplicate key.
func (r *Classifications) CreateGroup(ctx context.Context, key, name, description string) (core.ClassificationGroup, error) {
	row, err := r.queries.InsertClassificationGroup(ctx, sqlc.InsertClassificationGroupParams{
		Key: key, Name: name, Description: description,
	})
	if err != nil {
		return core.ClassificationGroup{}, mapError(err)
	}
	return mapClassificationGroup(row), nil
}

// UpdateGroup replaces name and description; ErrNotFound when missing.
func (r *Classifications) UpdateGroup(ctx context.Context, id int64, name, description string) (core.ClassificationGroup, error) {
	row, err := r.queries.UpdateClassificationGroup(ctx, sqlc.UpdateClassificationGroupParams{
		ID: id, Name: name, Description: description,
	})
	if err != nil {
		return core.ClassificationGroup{}, mapError(err)
	}
	group := mapClassificationGroup(row)
	if existing, err := r.GetGroup(ctx, id); err == nil && existing != nil {
		group.Keys = existing.Keys
	}
	return group, nil
}

// DeleteGroup removes a group with its keys; ErrNotFound when missing.
func (r *Classifications) DeleteGroup(ctx context.Context, id int64) error {
	rows, err := r.queries.DeleteClassificationGroup(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if rows == 0 {
		return core.ErrNotFound
	}
	return nil
}

// CreateKey stores a new key in a group; ErrConflict on a duplicate key.
func (r *Classifications) CreateKey(ctx context.Context, groupID int64, key, name, typ string, options []string, unit, description string) (core.ClassificationKey, error) {
	optionsJSON, err := json.Marshal(orEmptyStrings(options))
	if err != nil {
		return core.ClassificationKey{}, err
	}
	row, err := r.queries.InsertClassificationKey(ctx, sqlc.InsertClassificationKeyParams{
		GroupID: groupID, Key: key, Name: name, Type: typ, Options: optionsJSON, Unit: unit, Description: description,
	})
	if err != nil {
		return core.ClassificationKey{}, mapError(err)
	}
	return mapClassificationKey(row), nil
}

// UpdateKey replaces a key's editable attributes; ErrNotFound when missing.
func (r *Classifications) UpdateKey(ctx context.Context, id int64, name, typ string, options []string, unit, description string) (core.ClassificationKey, error) {
	optionsJSON, err := json.Marshal(orEmptyStrings(options))
	if err != nil {
		return core.ClassificationKey{}, err
	}
	row, err := r.queries.UpdateClassificationKey(ctx, sqlc.UpdateClassificationKeyParams{
		ID: id, Name: name, Type: typ, Options: optionsJSON, Unit: unit, Description: description,
	})
	if err != nil {
		return core.ClassificationKey{}, mapError(err)
	}
	return mapClassificationKey(row), nil
}

// DeleteKey removes a key; ErrNotFound when missing.
func (r *Classifications) DeleteKey(ctx context.Context, id int64) error {
	rows, err := r.queries.DeleteClassificationKey(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if rows == 0 {
		return core.ErrNotFound
	}
	return nil
}

func orEmptyStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func mapClassificationGroup(row sqlc.ClassificationGroup) core.ClassificationGroup {
	return core.ClassificationGroup{
		ID: row.ID, Key: row.Key, Name: row.Name, Description: row.Description,
		Keys: []core.ClassificationKey{},
	}
}

func mapClassificationKey(row sqlc.ClassificationKey) core.ClassificationKey {
	options := []string{}
	if len(row.Options) > 0 {
		_ = json.Unmarshal(row.Options, &options)
	}
	if options == nil {
		options = []string{}
	}
	return core.ClassificationKey{
		ID: row.ID, GroupID: row.GroupID, Key: row.Key, Name: row.Name,
		Type: row.Type, Options: options, Unit: row.Unit, Description: row.Description,
	}
}
