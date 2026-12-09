-- +goose Up
ALTER TABLE thumbnail_configs
    ADD COLUMN preserve_color BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN force_icc BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN preserve_metadata BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN use_cropbox BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN preserve_animation BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN downloadable BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN rasterize_svg BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE thumbnail_configs
    DROP COLUMN preserve_color,
    DROP COLUMN force_icc,
    DROP COLUMN preserve_metadata,
    DROP COLUMN use_cropbox,
    DROP COLUMN preserve_animation,
    DROP COLUMN downloadable,
    DROP COLUMN rasterize_svg;
