-- Thumbnail options à la Referenz-CMS: webp/auto formats (auto picks webp
-- when the encoder is available, jpeg otherwise) and the
-- high-resolution multiplier (1 = 1x, 2 = retina).

-- +goose Up
ALTER TABLE thumbnail_configs DROP CONSTRAINT IF EXISTS thumbnail_configs_format_check;
ALTER TABLE thumbnail_configs ADD CONSTRAINT thumbnail_configs_format_check
    CHECK (format IN ('jpeg', 'png', 'webp', 'auto'));
ALTER TABLE thumbnail_configs ADD COLUMN high_resolution REAL NOT NULL DEFAULT 1
    CHECK (high_resolution IN (0.5, 1, 1.5, 2, 3));

-- +goose Down
ALTER TABLE thumbnail_configs DROP COLUMN high_resolution;
ALTER TABLE thumbnail_configs DROP CONSTRAINT IF EXISTS thumbnail_configs_format_check;
ALTER TABLE thumbnail_configs ADD CONSTRAINT thumbnail_configs_format_check
    CHECK (format IN ('jpeg', 'png'));
