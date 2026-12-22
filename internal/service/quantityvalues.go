package service

// QuantityValueService (Mengenwerte): named units with
// abbreviation, base unit and conversion factor/offset. A unit
// converts to its base as value * factor + offset. Administration
// requires classes.manage.

import (
	"context"
	"encoding/csv"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// QuantityValueStore is the persistence the service needs.
type QuantityValueStore interface {
	List(ctx context.Context) ([]store.QuantityValue, error)
	Get(ctx context.Context, id string) (*store.QuantityValue, error)
	Create(ctx context.Context, unit store.QuantityValue) (store.QuantityValue, error)
	Update(ctx context.Context, unit store.QuantityValue) (store.QuantityValue, error)
	Delete(ctx context.Context, id string) error
}

// QuantityValueService manages the unit definitions.
type QuantityValueService struct {
	store QuantityValueStore
}

// NewQuantityValueService wires the service.
func NewQuantityValueService(store QuantityValueStore) *QuantityValueService {
	return &QuantityValueService{store: store}
}

// List returns all units.
func (s *QuantityValueService) List(ctx context.Context, access core.UserAccess) ([]store.QuantityValue, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return nil, core.ErrForbidden
	}
	return s.store.List(ctx)
}

// Create validates and stores a unit.
func (s *QuantityValueService) Create(ctx context.Context, access core.UserAccess, unit store.QuantityValue) (store.QuantityValue, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return store.QuantityValue{}, core.ErrForbidden
	}
	unit, err := normalizeQuantityValue(unit)
	if err != nil {
		return store.QuantityValue{}, err
	}
	return s.store.Create(ctx, unit)
}

// Update replaces a unit (id immutable).
func (s *QuantityValueService) Update(ctx context.Context, access core.UserAccess, unit store.QuantityValue) (store.QuantityValue, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return store.QuantityValue{}, core.ErrForbidden
	}
	unit, err := normalizeQuantityValue(unit)
	if err != nil {
		return store.QuantityValue{}, err
	}
	existing, err := s.store.Get(ctx, unit.ID)
	if err != nil {
		return store.QuantityValue{}, err
	}
	if existing == nil {
		return store.QuantityValue{}, core.ErrNotFound
	}
	return s.store.Update(ctx, unit)
}

// Delete removes a unit.
func (s *QuantityValueService) Delete(ctx context.Context, access core.UserAccess, id string) error {
	if !access.HasPermission(PermissionClassesManage) {
		return core.ErrForbidden
	}
	return s.store.Delete(ctx, strings.TrimSpace(id))
}

// ConvertToBase converts a measured value in the given unit (by
// abbreviation or id) to its base unit: value * factor + offset.
// Unknown units and zero factors report ErrNotFound/ErrInvalid so
// templates and shop code can fail soft.
func (s *QuantityValueService) ConvertToBase(ctx context.Context, unitKey string, value float64) (float64, string, error) {
	units, err := s.store.List(ctx)
	if err != nil {
		return 0, "", err
	}
	unit := findQuantityUnit(units, unitKey)
	if unit == nil {
		return 0, "", core.ErrNotFound
	}
	base := unit.BaseUnit
	if base == "" {
		base = unit.Abbreviation
	}
	return value*unit.Factor + unit.Offset, base, nil
}

// Unit returns one unit definition for the public render (no rights
// check: unit names and factors are not confidential); nil when unknown.
func (s *QuantityValueService) Unit(ctx context.Context, id string) *store.QuantityValue {
	units, err := s.store.List(ctx)
	if err != nil {
		return nil
	}
	return findQuantityUnit(units, id)
}

func findQuantityUnit(units []store.QuantityValue, key string) *store.QuantityValue {
	key = strings.TrimSpace(key)
	for i := range units {
		if strings.EqualFold(units[i].ID, key) || strings.EqualFold(units[i].Abbreviation, key) {
			return &units[i]
		}
	}
	return nil
}

// ExportCSV renders all units in the import format (id,
// abbreviation, name, base_unit, factor, offset, converter).
func (s *QuantityValueService) ExportCSV(ctx context.Context, access core.UserAccess) (string, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return "", core.ErrForbidden
	}
	units, err := s.store.List(ctx)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	w := csv.NewWriter(&b)
	w.Comma = ';'
	_ = w.Write([]string{"id", "abbreviation", "name", "base_unit", "factor", "offset", "converter"})
	for _, unit := range units {
		_ = w.Write([]string{
			csvCell(unit.ID), csvCell(unit.Abbreviation), csvCell(unit.Name), csvCell(unit.BaseUnit),
			strconv.FormatFloat(unit.Factor, 'g', -1, 64),
			strconv.FormatFloat(unit.Offset, 'g', -1, 64),
			csvCell(unit.Converter),
		})
	}
	w.Flush()
	return b.String(), w.Error()
}

// csvCell neutralizes spreadsheet formula injection in exported
// cells: a leading =, +, -, @, tab or CR would otherwise execute
// as a formula when the CSV is opened.
func csvCell(value string) string {
	if value == "" {
		return value
	}
	switch value[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + value
	}
	return value
}

// ImportCSV upserts units from the export format (create when the
// id is new, update when it exists). Returns the row count.
func (s *QuantityValueService) ImportCSV(ctx context.Context, access core.UserAccess, content string) (int, error) {
	if !access.HasPermission(PermissionClassesManage) {
		return 0, core.ErrForbidden
	}
	r := csv.NewReader(strings.NewReader(content))
	r.Comma = ';'
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	records, err := r.ReadAll()
	if err != nil {
		return 0, fmt.Errorf("%w: CSV: %v", core.ErrInvalid, err)
	}
	count := 0
	for i, record := range records {
		if i == 0 && len(record) > 0 && strings.EqualFold(strings.TrimSpace(record[0]), "id") {
			continue
		}
		if len(record) == 0 || strings.TrimSpace(record[0]) == "" {
			continue
		}
		get := func(idx int) string {
			if idx < len(record) {
				return strings.TrimSpace(record[idx])
			}
			return ""
		}
		factor, err := parseQuantityFloat(get(4), 1)
		if err != nil {
			return count, fmt.Errorf("%w: Line %d: factor", core.ErrInvalid, i+1)
		}
		offset, err := parseQuantityFloat(get(5), 0)
		if err != nil {
			return count, fmt.Errorf("%w: Line %d: offset", core.ErrInvalid, i+1)
		}
		unit := store.QuantityValue{
			ID: get(0), Abbreviation: get(1), Name: get(2), BaseUnit: get(3),
			Factor: factor, Offset: offset, Converter: get(6),
		}
		normalized, err := normalizeQuantityValue(unit)
		if err != nil {
			return count, err
		}
		existing, err := s.store.Get(ctx, normalized.ID)
		if err != nil {
			return count, err
		}
		if existing == nil {
			if _, err := s.store.Create(ctx, normalized); err != nil {
				return count, err
			}
		} else if _, err := s.store.Update(ctx, normalized); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

func parseQuantityFloat(text string, fallback float64) (float64, error) {
	text = strings.ReplaceAll(strings.TrimSpace(text), ",", ".")
	if text == "" {
		return fallback, nil
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, fmt.Errorf("invalid number %q", text)
	}
	return v, nil
}

// normalizeQuantityValue validates one unit: identifier id,
// non-empty abbreviation, finite numbers, factor != 0.
func normalizeQuantityValue(unit store.QuantityValue) (store.QuantityValue, error) {
	unit.ID = strings.ToLower(strings.TrimSpace(unit.ID))
	unit.Abbreviation = strings.TrimSpace(unit.Abbreviation)
	unit.Name = strings.TrimSpace(unit.Name)
	unit.BaseUnit = strings.TrimSpace(unit.BaseUnit)
	unit.Converter = strings.TrimSpace(unit.Converter)
	if !fields.IsIdentifier(unit.ID) {
		return store.QuantityValue{}, &ValidationError{
			Message: "The ID must be an identifier.",
			Fields:  map[string][]string{"id": {"invalid"}},
		}
	}
	if unit.Abbreviation == "" {
		return store.QuantityValue{}, &ValidationError{
			Message: "The abbreviation is missing.",
			Fields:  map[string][]string{"abbreviation": {"required"}},
		}
	}
	if math.IsInf(unit.Factor, 0) || math.IsNaN(unit.Factor) || unit.Factor == 0 {
		return store.QuantityValue{}, &ValidationError{
			Message: "The conversion factor must be a number other than 0.",
			Fields:  map[string][]string{"factor": {"invalid"}},
		}
	}
	if math.IsInf(unit.Offset, 0) || math.IsNaN(unit.Offset) {
		return store.QuantityValue{}, &ValidationError{
			Message: "The conversion offset must be a number.",
			Fields:  map[string][]string{"offset": {"invalid"}},
		}
	}
	return unit, nil
}
