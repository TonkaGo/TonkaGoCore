-- name: ListFieldCollections :many
SELECT * FROM field_collections ORDER BY key;

-- name: GetFieldCollection :one
SELECT * FROM field_collections WHERE key = $1;

-- name: InsertFieldCollection :one
INSERT INTO field_collections (key, title, fields, group_name, icon)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpdateFieldCollection :one
UPDATE field_collections
SET title = $2, fields = $3, group_name = $4, icon = $5, updated_at = now()
WHERE key = $1
RETURNING *;

-- name: DeleteFieldCollection :execrows
DELETE FROM field_collections WHERE key = $1;
