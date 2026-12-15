-- name: ListSelectOptions :many
SELECT * FROM select_options ORDER BY key;

-- name: GetSelectOption :one
SELECT * FROM select_options WHERE key = $1;

-- name: InsertSelectOption :one
INSERT INTO select_options (key, title, options, group_name, admin_only, source_class_key, source_field, source_filter)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: UpdateSelectOption :one
UPDATE select_options
SET title = $2, options = $3, group_name = $4, admin_only = $5, source_class_key = $6, source_field = $7, source_filter = $8, updated_at = now()
WHERE key = $1
RETURNING *;

-- name: DeleteSelectOption :execrows
DELETE FROM select_options WHERE key = $1;
