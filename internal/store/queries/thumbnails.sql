-- name: ListThumbnailConfigs :many
SELECT * FROM thumbnail_configs ORDER BY name;

-- name: GetThumbnailConfigByName :one
SELECT * FROM thumbnail_configs WHERE name = $1;

-- name: InsertThumbnailConfig :one
INSERT INTO thumbnail_configs (name, width, height, mode, format, quality, high_resolution, transformations, responsive, preserve_color, force_icc, preserve_metadata, use_cropbox, preserve_animation, downloadable, rasterize_svg, group_name, description, pipeline_only)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
RETURNING *;

-- name: UpdateThumbnailConfig :one
UPDATE thumbnail_configs SET width = $2, height = $3, mode = $4, format = $5, quality = $6, high_resolution = $7, transformations = COALESCE(sqlc.narg('transformations')::jsonb, transformations), responsive = COALESCE(sqlc.narg('responsive')::jsonb, responsive), preserve_color = COALESCE(sqlc.narg('preserve_color')::boolean, preserve_color), force_icc = COALESCE(sqlc.narg('force_icc')::boolean, force_icc), preserve_metadata = COALESCE(sqlc.narg('preserve_metadata')::boolean, preserve_metadata), use_cropbox = COALESCE(sqlc.narg('use_cropbox')::boolean, use_cropbox), preserve_animation = COALESCE(sqlc.narg('preserve_animation')::boolean, preserve_animation), downloadable = COALESCE(sqlc.narg('downloadable')::boolean, downloadable), rasterize_svg = COALESCE(sqlc.narg('rasterize_svg')::boolean, rasterize_svg), group_name = COALESCE(sqlc.narg('group_name')::text, group_name), description = COALESCE(sqlc.narg('description')::text, description), pipeline_only = COALESCE(sqlc.narg('pipeline_only')::boolean, pipeline_only), updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteThumbnailConfig :execrows
DELETE FROM thumbnail_configs WHERE id = $1;
