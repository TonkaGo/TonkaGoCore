-- +goose Up
ALTER TABLE thumbnail_configs
    ADD COLUMN transformations JSONB NOT NULL DEFAULT '[]'::jsonb
    CHECK (jsonb_typeof(transformations) = 'array');
ALTER TABLE thumbnail_configs DROP CONSTRAINT IF EXISTS thumbnail_configs_format_check;
ALTER TABLE thumbnail_configs ADD CONSTRAINT thumbnail_configs_format_check
    CHECK (format IN ('jpeg', 'png', 'webp', 'auto', 'gif', 'tiff', 'avif', 'original'));
