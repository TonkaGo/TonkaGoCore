package store

// Select options persistence: named value/label lists (Editor
// Select Options) referenced by class fields via options_provider.

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// SelectOption is one named value/label list.
type SelectOption struct {
	Key            string          `json:"key"`
	Title          string          `json:"title"`
	GroupName      string          `json:"group_name"`
	AdminOnly      bool            `json:"admin_only"`
	Options        json.RawMessage `json:"options"`
	SourceClassKey string          `json:"source_class_key"`
	SourceField    string          `json:"source_field"`
	SourceFilter   json.RawMessage `json:"source_filter"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

// SelectOptions provides the persistence.
type SelectOptions struct {
	queries *sqlc.Queries
}

func NewSelectOptions(queries *sqlc.Queries) *SelectOptions {
	return &SelectOptions{queries: queries}
}

// List returns all lists ordered by key.
func (r *SelectOptions) List(ctx context.Context) ([]SelectOption, error) {
	rows, err := r.queries.ListSelectOptions(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	result := make([]SelectOption, 0, len(rows))
	for _, row := range rows {
		result = append(result, mapSelectOption(row))
	}
	return result, nil
}

// Get returns nil when the list does not exist.
func (r *SelectOptions) Get(ctx context.Context, key string) (*SelectOption, error) {
	row, err := r.queries.GetSelectOption(ctx, key)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapSelectOption(row)
	return &mapped, nil
}

// Create stores a new list; ConflictError on a duplicate key.
func (r *SelectOptions) Create(ctx context.Context, key, title, groupName string, adminOnly bool, optionsJSON json.RawMessage, sourceClassKey, sourceField string, sourceFilter json.RawMessage) (SelectOption, error) {
	row, err := r.queries.InsertSelectOption(ctx, sqlc.InsertSelectOptionParams{
		Key: key, Title: title, Options: optionsJSON, GroupName: groupName, AdminOnly: adminOnly,
		SourceClassKey: sourceClassKey, SourceField: sourceField, SourceFilter: sourceFilter,
	})
	if err != nil {
		return SelectOption{}, mapError(err)
	}
	return mapSelectOption(row), nil
}

// Update replaces title and options; ErrNotFound when missing.
func (r *SelectOptions) Update(ctx context.Context, key, title, groupName string, adminOnly bool, optionsJSON json.RawMessage, sourceClassKey, sourceField string, sourceFilter json.RawMessage) (SelectOption, error) {
	row, err := r.queries.UpdateSelectOption(ctx, sqlc.UpdateSelectOptionParams{
		Key: key, Title: title, Options: optionsJSON, GroupName: groupName, AdminOnly: adminOnly,
		SourceClassKey: sourceClassKey, SourceField: sourceField, SourceFilter: sourceFilter,
	})
	if err != nil {
		return SelectOption{}, mapError(err)
	}
	return mapSelectOption(row), nil
}

// Delete removes a list; ErrNotFound when missing.
func (r *SelectOptions) Delete(ctx context.Context, key string) error {
	rows, err := r.queries.DeleteSelectOption(ctx, key)
	if err != nil {
		return mapError(err)
	}
	if rows == 0 {
		return core.ErrNotFound
	}
	return nil
}

func mapSelectOption(row sqlc.SelectOption) SelectOption {
	return SelectOption{
		Key:            row.Key,
		Title:          row.Title,
		GroupName:      row.GroupName,
		AdminOnly:      row.AdminOnly,
		Options:        row.Options,
		SourceClassKey: row.SourceClassKey,
		SourceField:    row.SourceField,
		SourceFilter:   row.SourceFilter,
		UpdatedAt:      row.UpdatedAt.Time,
	}
}
