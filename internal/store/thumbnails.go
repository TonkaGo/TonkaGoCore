package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store/sqlc"
)

// ThumbnailConfig is one configured thumbnail size (ARCHITECTURE.md §8).
type ThumbnailConfig = core.ThumbnailConfig

// ThumbnailConfigs provides thumbnail configuration persistence.
type ThumbnailConfigs struct {
	queries *sqlc.Queries
}

func NewThumbnailConfigs(queries *sqlc.Queries) *ThumbnailConfigs {
	return &ThumbnailConfigs{queries: queries}
}

// List returns all configs ordered by name.
func (r *ThumbnailConfigs) List(ctx context.Context) ([]ThumbnailConfig, error) {
	rows, err := r.queries.ListThumbnailConfigs(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	configs := make([]ThumbnailConfig, 0, len(rows))
	for _, row := range rows {
		config, err := mapThumbnailConfig(row)
		if err != nil {
			return nil, err
		}
		configs = append(configs, config)
	}
	return configs, nil
}

// GetByName returns nil when the config does not exist.
func (r *ThumbnailConfigs) GetByName(ctx context.Context, name string) (*ThumbnailConfig, error) {
	row, err := r.queries.GetThumbnailConfigByName(ctx, name)
	if err != nil {
		if mapError(err) == core.ErrNotFound {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped, err := mapThumbnailConfig(row)
	if err != nil {
		return nil, err
	}
	return &mapped, nil
}

// Insert stores a new config; ConflictError on a duplicate name.
func (r *ThumbnailConfigs) Insert(ctx context.Context, config ThumbnailConfig) (ThumbnailConfig, error) {
	transforms, err := marshalThumbnailTransforms(config.Transformations)
	if err != nil {
		return ThumbnailConfig{}, err
	}
	row, err := r.queries.InsertThumbnailConfig(ctx, sqlc.InsertThumbnailConfigParams{
		Name:            config.Name,
		Width:           int32(config.Width),
		Height:          int32(config.Height),
		Mode:            config.Mode,
		Format:          config.Format,
		Quality:         int32(config.Quality),
		HighResolution:  pgFloat(config.HighResolution),
		Transformations: transforms,
	})
	if err != nil {
		return ThumbnailConfig{}, mapError(err)
	}
	return mapThumbnailConfig(row)
}

// Update replaces a config; ErrNotFound when it does not exist.
func (r *ThumbnailConfigs) Update(ctx context.Context, config ThumbnailConfig) (ThumbnailConfig, error) {
	var transforms []byte
	if config.Transformations != nil {
		var err error
		transforms, err = marshalThumbnailTransforms(config.Transformations)
		if err != nil {
			return ThumbnailConfig{}, err
		}
	}
	row, err := r.queries.UpdateThumbnailConfig(ctx, sqlc.UpdateThumbnailConfigParams{
		ID:              config.ID,
		Width:           int32(config.Width),
		Height:          int32(config.Height),
		Mode:            config.Mode,
		Format:          config.Format,
		Quality:         int32(config.Quality),
		HighResolution:  pgFloat(config.HighResolution),
		Transformations: transforms,
	})
	if err != nil {
		return ThumbnailConfig{}, mapError(err)
	}
	return mapThumbnailConfig(row)
}

func marshalThumbnailTransforms(transforms []core.ThumbnailTransform) ([]byte, error) {
	if transforms == nil {
		transforms = []core.ThumbnailTransform{}
	}
	data, err := json.Marshal(transforms)
	if err != nil {
		return nil, fmt.Errorf("encode thumbnail transformations: %w", err)
	}
	return data, nil
}

// pgFloat maps 0 (unset) to the 1x default.
func pgFloat(value float64) float32 {
	if value == 0 {
		value = 1
	}
	return float32(value)
}

// Delete removes a config; ErrNotFound when it does not exist.
func (r *ThumbnailConfigs) Delete(ctx context.Context, id int64) error {
	affected, err := r.queries.DeleteThumbnailConfig(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

func mapThumbnailConfig(row sqlc.ThumbnailConfig) (ThumbnailConfig, error) {
	var transforms []core.ThumbnailTransform
	if err := json.Unmarshal(row.Transformations, &transforms); err != nil {
		return ThumbnailConfig{}, fmt.Errorf("decode thumbnail transformations: %w", err)
	}
	highRes := float64(row.HighResolution)
	if row.HighResolution == 0 {
		highRes = 1
	}
	return ThumbnailConfig{
		ID:              row.ID,
		Name:            row.Name,
		Width:           int(row.Width),
		Height:          int(row.Height),
		Mode:            row.Mode,
		Format:          row.Format,
		Quality:         int(row.Quality),
		HighResolution:  highRes,
		Transformations: transforms,
	}, nil
}
