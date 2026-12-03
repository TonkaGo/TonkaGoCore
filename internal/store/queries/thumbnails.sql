-- name: ListThumbnailConfigs :many
SELECT * FROM thumbnail_configs ORDER BY name;

-- name: GetThumbnailConfigByName :one
SELECT * FROM thumbnail_configs WHERE name = $1;

-- name: InsertThumbnailConfig :one
INSERT INTO thumbnail_configs (name, width, height, mode, format, quality)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateThumbnailConfig :one
UPDATE thumbnail_configs SET width = $2, height = $3, mode = $4, format = $5, quality = $6, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteThumbnailConfig :execrows
DELETE FROM thumbnail_configs WHERE id = $1;
