-- name: ListVideoThumbnailConfigs :many
SELECT * FROM video_thumbnail_configs
ORDER BY group_name, name;

-- name: GetVideoThumbnailConfigByName :one
SELECT * FROM video_thumbnail_configs
WHERE name = $1::text;

-- name: GetVideoThumbnailConfigByID :one
SELECT * FROM video_thumbnail_configs
WHERE id = $1;

-- name: InsertVideoThumbnailConfig :one
INSERT INTO video_thumbnail_configs (
    name, group_name, description, width, height, mode, format,
    quality, high_resolution, frame_time, poster_format,
    responsive, responsive_variants, preserve_color, preserve_metadata
) VALUES (
    sqlc.arg('name')::text,
    sqlc.arg('group_name')::text,
    sqlc.arg('description')::text,
    sqlc.arg('width')::integer,
    sqlc.arg('height')::integer,
    sqlc.arg('mode')::text,
    sqlc.arg('format')::text,
    sqlc.arg('quality')::integer,
    sqlc.arg('high_resolution')::double precision,
    sqlc.arg('frame_time')::double precision,
    sqlc.arg('poster_format')::text,
    sqlc.arg('responsive')::boolean,
    sqlc.arg('responsive_variants')::jsonb,
    sqlc.arg('preserve_color')::boolean,
    sqlc.arg('preserve_metadata')::boolean
)
RETURNING *;

-- name: UpdateVideoThumbnailConfig :one
UPDATE video_thumbnail_configs SET
    name = COALESCE(sqlc.narg('name'), name),
    group_name = COALESCE(sqlc.narg('group_name'), group_name),
    description = COALESCE(sqlc.narg('description'), description),
    width = COALESCE(sqlc.narg('width'), width),
    height = COALESCE(sqlc.narg('height'), height),
    mode = COALESCE(sqlc.narg('mode'), mode),
    format = COALESCE(sqlc.narg('format'), format),
    quality = COALESCE(sqlc.narg('quality'), quality),
    high_resolution = COALESCE(sqlc.narg('high_resolution'), high_resolution),
    frame_time = COALESCE(sqlc.narg('frame_time'), frame_time),
    poster_format = COALESCE(sqlc.narg('poster_format'), poster_format),
    responsive = COALESCE(sqlc.narg('responsive'), responsive),
    responsive_variants = COALESCE(sqlc.narg('responsive_variants'), responsive_variants),
    preserve_color = COALESCE(sqlc.narg('preserve_color'), preserve_color),
    preserve_metadata = COALESCE(sqlc.narg('preserve_metadata'), preserve_metadata),
    updated_at = now()
WHERE id = sqlc.arg('id')::bigint
RETURNING *;

-- name: DeleteVideoThumbnailConfig :execrows
DELETE FROM video_thumbnail_configs
WHERE id = $1;

-- name: UpsertVideoRendition :one
INSERT INTO video_renditions (
    asset_id, config_name, variant, media, format, width, height,
    storage_key, poster_key, checksum, size_bytes, status, error, attempts
) VALUES (
    sqlc.arg('asset_id')::bigint,
    sqlc.arg('config_name')::text,
    sqlc.arg('variant')::integer,
    sqlc.arg('media')::text,
    sqlc.arg('format')::text,
    sqlc.arg('width')::integer,
    sqlc.arg('height')::integer,
    sqlc.arg('storage_key')::text,
    sqlc.arg('poster_key')::text,
    sqlc.arg('checksum')::text,
    sqlc.arg('size_bytes')::bigint,
    sqlc.arg('status')::text,
    sqlc.arg('error')::text,
    sqlc.arg('attempts')::integer
)
ON CONFLICT (asset_id, config_name, variant) DO UPDATE SET
    media = EXCLUDED.media,
    format = EXCLUDED.format,
    width = EXCLUDED.width,
    height = EXCLUDED.height,
    storage_key = EXCLUDED.storage_key,
    poster_key = EXCLUDED.poster_key,
    checksum = EXCLUDED.checksum,
    size_bytes = EXCLUDED.size_bytes,
    status = EXCLUDED.status,
    error = EXCLUDED.error,
    attempts = EXCLUDED.attempts,
    updated_at = now()
RETURNING *;

-- name: ClaimVideoRendition :execrows
-- Queues a rendition for exactly one caller: a finished, queued or running
-- one is not claimed. Queued rows a stopped process left behind are free
-- again after a day.
INSERT INTO video_renditions (
    asset_id, config_name, variant, media, format, width, height,
    storage_key, poster_key, checksum, size_bytes, status, error, attempts
) VALUES (
    sqlc.arg('asset_id')::bigint, sqlc.arg('config_name')::text, sqlc.arg('variant')::integer,
    sqlc.arg('media')::text, sqlc.arg('format')::text, sqlc.arg('width')::integer, sqlc.arg('height')::integer,
    '', '', '', 0, 'queued', '', 0
)
ON CONFLICT (asset_id, config_name, variant) DO UPDATE SET
    media = EXCLUDED.media,
    format = EXCLUDED.format,
    width = EXCLUDED.width,
    height = EXCLUDED.height,
    storage_key = '',
    poster_key = '',
    checksum = '',
    size_bytes = 0,
    status = 'queued',
    error = '',
    attempts = CASE WHEN sqlc.arg('reset_attempts')::boolean THEN 0 ELSE video_renditions.attempts END,
    updated_at = now()
WHERE video_renditions.status = 'error'
   OR (video_renditions.status = 'done' AND (video_renditions.storage_key = '' OR video_renditions.poster_key = ''))
   OR (video_renditions.status IN ('queued', 'rendering') AND video_renditions.updated_at < now() - interval '1 day');

-- name: GetVideoRendition :one
SELECT * FROM video_renditions
WHERE asset_id = $1 AND config_name = $2 AND variant = $3;

-- name: ListVideoRenditions :many
SELECT * FROM video_renditions
WHERE asset_id = $1 AND config_name = $2
ORDER BY variant;

-- name: UpdateVideoRenditionStatus :execrows
UPDATE video_renditions SET
    status = $4::text,
    error = $5::text,
    storage_key = CASE WHEN sqlc.narg('storage_key')::text IS NOT NULL AND sqlc.narg('storage_key')::text <> '' THEN sqlc.narg('storage_key')::text ELSE storage_key END,
    poster_key = CASE WHEN sqlc.narg('poster_key')::text IS NOT NULL AND sqlc.narg('poster_key')::text <> '' THEN sqlc.narg('poster_key')::text ELSE poster_key END,
    checksum = CASE WHEN sqlc.narg('checksum')::text IS NOT NULL AND sqlc.narg('checksum')::text <> '' THEN sqlc.narg('checksum')::text ELSE checksum END,
    size_bytes = COALESCE(sqlc.narg('size_bytes')::bigint, size_bytes),
    width = COALESCE(sqlc.narg('width')::integer, width),
    height = COALESCE(sqlc.narg('height')::integer, height),
    updated_at = now()
WHERE asset_id = $1 AND config_name = $2 AND variant = $3;

-- name: DeleteVideoRenditionsForAsset :execrows
DELETE FROM video_renditions
WHERE asset_id = $1;

-- name: DeleteVideoRenditionsForConfig :execrows
DELETE FROM video_renditions
WHERE config_name = $1;

-- name: IncrementVideoRenditionAttempts :execrows
UPDATE video_renditions SET attempts = attempts + 1, updated_at = now()
WHERE asset_id = $1 AND config_name = $2 AND variant = $3;
