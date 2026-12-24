package store

// Quantity values persistence (Mengenwerte): named units
// with conversion to a base unit.

import (
	"context"
	"errors"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// QuantityValue is one unit definition.
type QuantityValue struct {
	ID           string    `json:"id"`
	Abbreviation string    `json:"abbreviation"`
	Name         string    `json:"name"`
	BaseUnit     string    `json:"base_unit"`
	Factor       float64   `json:"factor"`
	Offset       float64   `json:"offset"`
	Converter    string    `json:"converter"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// QuantityValues provides the persistence.
type QuantityValues struct {
	queries *sqlc.Queries
}

func NewQuantityValues(queries *sqlc.Queries) *QuantityValues {
	return &QuantityValues{queries: queries}
}

// List returns all units ordered by id.
func (r *QuantityValues) List(ctx context.Context) ([]QuantityValue, error) {
	rows, err := r.queries.ListQuantityValues(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	result := make([]QuantityValue, 0, len(rows))
	for _, row := range rows {
		result = append(result, mapQuantityValue(row))
	}
	return result, nil
}

// Get returns nil when the unit does not exist.
func (r *QuantityValues) Get(ctx context.Context, id string) (*QuantityValue, error) {
	row, err := r.queries.GetQuantityValue(ctx, id)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapQuantityValue(row)
	return &mapped, nil
}

// Create stores a new unit; conflict on a duplicate id.
func (r *QuantityValues) Create(ctx context.Context, unit QuantityValue) (QuantityValue, error) {
	row, err := r.queries.InsertQuantityValue(ctx, sqlc.InsertQuantityValueParams{
		ID: unit.ID, Abbreviation: unit.Abbreviation, Name: unit.Name,
		BaseUnit: unit.BaseUnit, Factor: unit.Factor, Offset: unit.Offset, Converter: unit.Converter,
	})
	if err != nil {
		return QuantityValue{}, mapError(err)
	}
	return mapQuantityValue(row), nil
}

// Update replaces a unit; ErrNotFound when missing.
func (r *QuantityValues) Update(ctx context.Context, unit QuantityValue) (QuantityValue, error) {
	row, err := r.queries.UpdateQuantityValue(ctx, sqlc.UpdateQuantityValueParams{
		ID: unit.ID, Abbreviation: unit.Abbreviation, Name: unit.Name,
		BaseUnit: unit.BaseUnit, Factor: unit.Factor, Offset: unit.Offset, Converter: unit.Converter,
	})
	if err != nil {
		return QuantityValue{}, mapError(err)
	}
	return mapQuantityValue(row), nil
}

// Delete removes a unit; ErrNotFound when missing.
func (r *QuantityValues) Delete(ctx context.Context, id string) error {
	rows, err := r.queries.DeleteQuantityValue(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if rows == 0 {
		return core.ErrNotFound
	}
	return nil
}

func mapQuantityValue(row sqlc.QuantityValue) QuantityValue {
	return QuantityValue{
		ID: row.ID, Abbreviation: row.Abbreviation, Name: row.Name,
		BaseUnit: row.BaseUnit, Factor: row.Factor, Offset: row.Offset,
		Converter: row.Converter, UpdatedAt: row.UpdatedAt.Time,
	}
}
