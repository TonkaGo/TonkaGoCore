package store

// Field collections persistence (editor-style): reusable named field
// sets referenced by class fields of type 'fieldcollection'.

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// FieldCollection is one named field set definition.
type FieldCollection struct {
	Key       string          `json:"key"`
	Title     string          `json:"title"`
	GroupName string          `json:"group_name"`
	Icon      string          `json:"icon"`
	Fields    json.RawMessage `json:"fields"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// FieldCollections provides the persistence.
type FieldCollections struct {
	queries *sqlc.Queries
}

func NewFieldCollections(queries *sqlc.Queries) *FieldCollections {
	return &FieldCollections{queries: queries}
}

// List returns all collections ordered by key.
func (r *FieldCollections) List(ctx context.Context) ([]FieldCollection, error) {
	rows, err := r.queries.ListFieldCollections(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	result := make([]FieldCollection, 0, len(rows))
	for _, row := range rows {
		result = append(result, mapFieldCollection(row))
	}
	return result, nil
}

// Get returns nil when the collection does not exist.
func (r *FieldCollections) Get(ctx context.Context, key string) (*FieldCollection, error) {
	row, err := r.queries.GetFieldCollection(ctx, key)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapFieldCollection(row)
	return &mapped, nil
}

// Create stores a new collection; ConflictError on a duplicate key.
func (r *FieldCollections) Create(ctx context.Context, key, title, groupName, icon string, fieldsJSON json.RawMessage) (FieldCollection, error) {
	row, err := r.queries.InsertFieldCollection(ctx, sqlc.InsertFieldCollectionParams{
		Key: key, Title: title, Fields: fieldsJSON, GroupName: groupName, Icon: icon,
	})
	if err != nil {
		return FieldCollection{}, mapError(err)
	}
	return mapFieldCollection(row), nil
}

// Update replaces title and fields; ErrNotFound when missing.
func (r *FieldCollections) Update(ctx context.Context, key, title, groupName, icon string, fieldsJSON json.RawMessage) (FieldCollection, error) {
	row, err := r.queries.UpdateFieldCollection(ctx, sqlc.UpdateFieldCollectionParams{
		Key: key, Title: title, Fields: fieldsJSON,
	})
	if err != nil {
		return FieldCollection{}, mapError(err)
	}
	return mapFieldCollection(row), nil
}

// Delete removes a collection; ErrNotFound when missing.
func (r *FieldCollections) Delete(ctx context.Context, key string) error {
	affected, err := r.queries.DeleteFieldCollection(ctx, key)
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

func mapFieldCollection(row sqlc.FieldCollection) FieldCollection {
	return FieldCollection{
		Key:       row.Key,
		Title:     row.Title,
		Fields:    row.Fields,
		UpdatedAt: row.UpdatedAt.Time,
	}
}
