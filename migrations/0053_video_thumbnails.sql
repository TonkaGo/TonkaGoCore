-- +goose Up
-- ReferenceCMS-style video thumbnail configs (separate from image
-- thumbnails, fewer options): a named config transcodes a video
-- into renditions at several widths/formats; a poster frame is
-- extracted at frame_time. Rendered renditions live in
-- video_renditions (0054).
CREATE TABLE IF NOT EXISTS video_thumbnail_configs (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    group_name TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    width INTEGER NOT NULL DEFAULT 0,
    height INTEGER NOT NULL DEFAULT 0,
    mode TEXT NOT NULL DEFAULT 'fit',
    format TEXT NOT NULL DEFAULT 'auto',
    quality INTEGER NOT NULL DEFAULT 82,
    high_resolution DOUBLE PRECISION NOT NULL DEFAULT 1,
    frame_time DOUBLE PRECISION NOT NULL DEFAULT 1,
    poster_format TEXT NOT NULL DEFAULT 'jpeg',
    responsive BOOLEAN NOT NULL DEFAULT FALSE,
    responsive_variants JSONB NOT NULL DEFAULT '[]'::jsonb,
    preserve_color BOOLEAN NOT NULL DEFAULT FALSE,
    preserve_metadata BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS video_thumbnail_configs;
