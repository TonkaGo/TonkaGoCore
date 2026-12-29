package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
)

// VideoThumbnailConfigs provides video thumbnail configuration and
// rendition persistence.
type VideoThumbnailConfigs struct {
	queries *sqlc.Queries
}

func NewVideoThumbnailConfigs(queries *sqlc.Queries) *VideoThumbnailConfigs {
	return &VideoThumbnailConfigs{queries: queries}
}

// List returns all video configs ordered by group/name.
func (r *VideoThumbnailConfigs) List(ctx context.Context) ([]core.VideoThumbnailConfig, error) {
	rows, err := r.queries.ListVideoThumbnailConfigs(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	configs := make([]core.VideoThumbnailConfig, 0, len(rows))
	for _, row := range rows {
		config, err := mapVideoThumbnailConfig(row)
		if err != nil {
			return nil, err
		}
		configs = append(configs, config)
	}
	return configs, nil
}

// GetByName returns nil when the config does not exist.
func (r *VideoThumbnailConfigs) GetByName(ctx context.Context, name string) (*core.VideoThumbnailConfig, error) {
	row, err := r.queries.GetVideoThumbnailConfigByName(ctx, name)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped, err := mapVideoThumbnailConfig(row)
	if err != nil {
		return nil, err
	}
	return &mapped, nil
}

// GetByID returns nil when the config does not exist.
func (r *VideoThumbnailConfigs) GetByID(ctx context.Context, id int64) (*core.VideoThumbnailConfig, error) {
	row, err := r.queries.GetVideoThumbnailConfigByID(ctx, id)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped, err := mapVideoThumbnailConfig(row)
	if err != nil {
		return nil, err
	}
	return &mapped, nil
}

// Insert stores a new config; ConflictError on a duplicate name.
func (r *VideoThumbnailConfigs) Insert(ctx context.Context, config core.VideoThumbnailConfig) (core.VideoThumbnailConfig, error) {
	variants, err := marshalVideoResponsive(config.ResponsiveVariants)
	if err != nil {
		return core.VideoThumbnailConfig{}, err
	}
	row, err := r.queries.InsertVideoThumbnailConfig(ctx, sqlc.InsertVideoThumbnailConfigParams{
		Name:               config.Name,
		GroupName:          config.GroupName,
		Description:        config.Description,
		Width:              int32(config.Width),
		Height:             int32(config.Height),
		Mode:               config.Mode,
		Format:             config.Format,
		Quality:            int32(config.Quality),
		HighResolution:     config.HighResolution,
		FrameTime:          config.FrameTime,
		PosterFormat:       config.PosterFormat,
		Responsive:         config.Responsive,
		ResponsiveVariants: variants,
		PreserveColor:      config.PreserveColor,
		PreserveMetadata:   config.PreserveMetadata,
	})
	if err != nil {
		return core.VideoThumbnailConfig{}, mapError(err)
	}
	return mapVideoThumbnailConfig(row)
}

// Update replaces a config; ErrNotFound when it does not exist.
func (r *VideoThumbnailConfigs) Update(ctx context.Context, config core.VideoThumbnailConfig) (core.VideoThumbnailConfig, error) {
	var variants []byte
	if config.ResponsiveVariants != nil {
		var err error
		variants, err = marshalVideoResponsive(config.ResponsiveVariants)
		if err != nil {
			return core.VideoThumbnailConfig{}, err
		}
	}
	var (
		name, groupName, description, mode, format, posterFormat *string
		width, height, quality                                   *int32
		highResolution, frameTime                                *float64
		responsive, preserveColor, preserveMetadata              *bool
		variantsArg                                              []byte
	)
	if config.ResponsiveVariants != nil {
		variantsArg = variants
		responsive = &config.Responsive
		preserveColor = &config.PreserveColor
		preserveMetadata = &config.PreserveMetadata
	}
	if config.Name != "" {
		name = &config.Name
	}
	if config.GroupName != "" {
		groupName = &config.GroupName
	}
	if config.Description != "" {
		description = &config.Description
	}
	if config.Width != 0 {
		v := int32(config.Width)
		width = &v
	}
	if config.Height != 0 {
		v := int32(config.Height)
		height = &v
	}
	if config.Mode != "" {
		mode = &config.Mode
	}
	if config.Format != "" {
		format = &config.Format
	}
	if config.Quality != 0 {
		v := int32(config.Quality)
		quality = &v
	}
	if config.HighResolution != 0 {
		v := config.HighResolution
		highResolution = &v
	}
	if config.FrameTime != 0 {
		v := config.FrameTime
		frameTime = &v
	}
	if config.PosterFormat != "" {
		posterFormat = &config.PosterFormat
	}
	row, err := r.queries.UpdateVideoThumbnailConfig(ctx, sqlc.UpdateVideoThumbnailConfigParams{
		ID:                 config.ID,
		Name:               name,
		GroupName:          groupName,
		Description:        description,
		Width:              width,
		Height:             height,
		Mode:               mode,
		Format:             format,
		Quality:            quality,
		HighResolution:     highResolution,
		FrameTime:          frameTime,
		PosterFormat:       posterFormat,
		Responsive:         responsive,
		ResponsiveVariants: variantsArg,
		PreserveColor:      preserveColor,
		PreserveMetadata:   preserveMetadata,
	})
	if err != nil {
		return core.VideoThumbnailConfig{}, mapError(err)
	}
	return mapVideoThumbnailConfig(row)
}

// Delete removes a config and its renditions; ErrNotFound when absent.
func (r *VideoThumbnailConfigs) Delete(ctx context.Context, id int64) error {
	config, err := r.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if config != nil {
		if _, err := r.queries.DeleteVideoRenditionsForConfig(ctx, config.Name); err != nil {
			return mapError(err)
		}
	}
	affected, err := r.queries.DeleteVideoThumbnailConfig(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// UpsertRendition stores one rendition row (create or replace).
func (r *VideoThumbnailConfigs) UpsertRendition(ctx context.Context, rendition core.VideoRendition) (core.VideoRendition, error) {
	row, err := r.queries.UpsertVideoRendition(ctx, sqlc.UpsertVideoRenditionParams{
		AssetID:    rendition.AssetID,
		ConfigName: rendition.ConfigName,
		Variant:    int32(rendition.Variant),
		Media:      rendition.Media,
		Format:     rendition.Format,
		Width:      int32(rendition.Width),
		Height:     int32(rendition.Height),
		StorageKey: rendition.StorageKey,
		PosterKey:  rendition.PosterKey,
		Checksum:   rendition.Checksum,
		SizeBytes:  rendition.SizeBytes,
		Status:     rendition.Status,
		Error:      rendition.Error,
		Attempts:   int32(rendition.Attempts),
	})
	if err != nil {
		return core.VideoRendition{}, mapError(err)
	}
	return mapVideoRendition(row), nil
}

// ClaimRendition queues a rendition and reports whether this call did it;
// only then may the caller render it.
func (r *VideoThumbnailConfigs) ClaimRendition(ctx context.Context, rendition core.VideoRendition, resetAttempts bool) (bool, error) {
	rows, err := r.queries.ClaimVideoRendition(ctx, sqlc.ClaimVideoRenditionParams{
		AssetID: rendition.AssetID, ConfigName: rendition.ConfigName, Variant: int32(rendition.Variant),
		Media: rendition.Media, Format: rendition.Format,
		Width: int32(rendition.Width), Height: int32(rendition.Height), ResetAttempts: resetAttempts,
	})
	if err != nil {
		return false, mapError(err)
	}
	return rows > 0, nil
}

// GetRendition returns nil when no rendition exists.
func (r *VideoThumbnailConfigs) GetRendition(ctx context.Context, assetID int64, configName string, variant int) (*core.VideoRendition, error) {
	row, err := r.queries.GetVideoRendition(ctx, sqlc.GetVideoRenditionParams{
		AssetID: assetID, ConfigName: configName, Variant: int32(variant),
	})
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	mapped := mapVideoRendition(row)
	return &mapped, nil
}

// ListRenditions returns all renditions of one asset under one config.
func (r *VideoThumbnailConfigs) ListRenditions(ctx context.Context, assetID int64, configName string) ([]core.VideoRendition, error) {
	rows, err := r.queries.ListVideoRenditions(ctx, sqlc.ListVideoRenditionsParams{
		AssetID: assetID, ConfigName: configName,
	})
	if err != nil {
		return nil, mapError(err)
	}
	renditions := make([]core.VideoRendition, 0, len(rows))
	for _, row := range rows {
		renditions = append(renditions, mapVideoRendition(row))
	}
	return renditions, nil
}

// UpdateRenditionStatus patches status/output fields of one rendition.
func (r *VideoThumbnailConfigs) UpdateRenditionStatus(ctx context.Context, assetID int64, configName string, variant int, status, errorText, storageKey, posterKey, checksum string, sizeBytes int64, width, height int) error {
	params := sqlc.UpdateVideoRenditionStatusParams{
		AssetID: assetID, ConfigName: configName, Variant: int32(variant),
		Column4: status, Column5: errorText,
	}
	if storageKey != "" {
		params.StorageKey = &storageKey
	}
	if posterKey != "" {
		params.PosterKey = &posterKey
	}
	if checksum != "" {
		params.Checksum = &checksum
	}
	if sizeBytes > 0 {
		params.SizeBytes = &sizeBytes
	}
	if width > 0 {
		v := int32(width)
		params.Width = &v
	}
	if height > 0 {
		v := int32(height)
		params.Height = &v
	}
	affected, err := r.queries.UpdateVideoRenditionStatus(ctx, params)
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// IncrementRenditionAttempts bumps the render attempt counter used
// by the service-side automatic-retry cap.
func (r *VideoThumbnailConfigs) IncrementRenditionAttempts(ctx context.Context, assetID int64, configName string, variant int) error {
	affected, err := r.queries.IncrementVideoRenditionAttempts(ctx, sqlc.IncrementVideoRenditionAttemptsParams{
		AssetID: assetID, ConfigName: configName, Variant: int32(variant),
	})
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// DeleteRenditionsForAsset removes all renditions of one asset.
func (r *VideoThumbnailConfigs) DeleteRenditionsForAsset(ctx context.Context, assetID int64) error {
	_, err := r.queries.DeleteVideoRenditionsForAsset(ctx, assetID)
	if err != nil {
		return mapError(err)
	}
	return nil
}

func marshalVideoResponsive(variants []core.VideoResponsiveVariant) ([]byte, error) {
	if variants == nil {
		variants = []core.VideoResponsiveVariant{}
	}
	data, err := json.Marshal(variants)
	if err != nil {
		return nil, fmt.Errorf("encode video responsive variants: %w", err)
	}
	return data, nil
}

func mapVideoThumbnailConfig(row sqlc.VideoThumbnailConfig) (core.VideoThumbnailConfig, error) {
	var variants []core.VideoResponsiveVariant
	if len(row.ResponsiveVariants) > 0 {
		if err := json.Unmarshal(row.ResponsiveVariants, &variants); err != nil {
			return core.VideoThumbnailConfig{}, fmt.Errorf("decode video responsive variants: %w", err)
		}
	}
	return core.VideoThumbnailConfig{
		ID:                 row.ID,
		Name:               row.Name,
		GroupName:          row.GroupName,
		Description:        row.Description,
		Width:              int(row.Width),
		Height:             int(row.Height),
		Mode:               row.Mode,
		Format:             row.Format,
		Quality:            int(row.Quality),
		HighResolution:     row.HighResolution,
		FrameTime:          row.FrameTime,
		PosterFormat:       row.PosterFormat,
		Responsive:         row.Responsive,
		ResponsiveVariants: variants,
		PreserveColor:      row.PreserveColor,
		PreserveMetadata:   row.PreserveMetadata,
		CreatedAt:          formatTime(row.CreatedAt),
		UpdatedAt:          formatTime(row.UpdatedAt),
	}, nil
}

func mapVideoRendition(row sqlc.VideoRendition) core.VideoRendition {
	return core.VideoRendition{
		ID:         row.ID,
		AssetID:    row.AssetID,
		ConfigName: row.ConfigName,
		Variant:    int(row.Variant),
		Media:      row.Media,
		Format:     row.Format,
		Width:      int(row.Width),
		Height:     int(row.Height),
		StorageKey: row.StorageKey,
		PosterKey:  row.PosterKey,
		Checksum:   row.Checksum,
		SizeBytes:  row.SizeBytes,
		Status:     row.Status,
		Error:      row.Error,
		CreatedAt:  formatTime(row.CreatedAt),
		UpdatedAt:  formatTime(row.UpdatedAt),
		Attempts:   int(row.Attempts),
	}
}

func formatTime(t pgtype.Timestamptz) string {
	if !t.Valid {
		return ""
	}
	return t.Time.Format(time.RFC3339)
}
