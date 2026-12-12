-- +goose Up
-- Background-rendered video variants (renditions) per asset and
-- video thumbnail config: the transcodes for mobile/tablet/desktop
-- plus the poster frame, tracked with status so the studio can show
-- progress and delivery can fall back to the original until ready.
CREATE TABLE IF NOT EXISTS video_renditions (
    id BIGSERIAL PRIMARY KEY,
    asset_id BIGINT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    config_name TEXT NOT NULL,
    variant INTEGER NOT NULL DEFAULT -1,
    media TEXT NOT NULL DEFAULT '',
    format TEXT NOT NULL DEFAULT 'mp4',
    width INTEGER NOT NULL DEFAULT 0,
    height INTEGER NOT NULL DEFAULT 0,
    storage_key TEXT NOT NULL DEFAULT '',
    poster_key TEXT NOT NULL DEFAULT '',
    checksum TEXT NOT NULL DEFAULT '',
    size_bytes BIGINT NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'queued',
    error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (asset_id, config_name, variant)
);

CREATE INDEX IF NOT EXISTS video_renditions_asset_idx
    ON video_renditions (asset_id, config_name);

-- +goose Down
DROP TABLE IF EXISTS video_renditions;
