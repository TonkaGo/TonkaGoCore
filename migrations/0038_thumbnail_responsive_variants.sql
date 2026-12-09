-- +goose Up
ALTER TABLE thumbnail_configs
    ADD COLUMN responsive JSONB NOT NULL DEFAULT '[]'::jsonb
    CHECK (jsonb_typeof(responsive) = 'array');

-- +goose Down
ALTER TABLE thumbnail_configs DROP COLUMN responsive;
