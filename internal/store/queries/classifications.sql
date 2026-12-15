-- name: ListClassificationGroups :many
SELECT * FROM classification_groups ORDER BY key;

-- name: ListAllClassificationKeys :many
SELECT * FROM classification_keys ORDER BY group_id, key;

-- name: GetClassificationGroup :one
SELECT * FROM classification_groups WHERE id = sqlc.arg('id');

-- name: InsertClassificationGroup :one
INSERT INTO classification_groups (key, name, description)
VALUES (sqlc.arg('key'), sqlc.arg('name'), sqlc.arg('description'))
RETURNING *;

-- name: UpdateClassificationGroup :one
UPDATE classification_groups
SET name = sqlc.arg('name'), description = sqlc.arg('description'), updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: DeleteClassificationGroup :execrows
DELETE FROM classification_groups WHERE id = sqlc.arg('id');

-- name: InsertClassificationKey :one
INSERT INTO classification_keys (group_id, key, name, type, options, unit, description)
VALUES (sqlc.arg('group_id'), sqlc.arg('key'), sqlc.arg('name'), sqlc.arg('type'), sqlc.arg('options'), sqlc.arg('unit'), sqlc.arg('description'))
RETURNING *;

-- name: UpdateClassificationKey :one
UPDATE classification_keys
SET name = sqlc.arg('name'), type = sqlc.arg('type'), options = sqlc.arg('options'), unit = sqlc.arg('unit'), description = sqlc.arg('description'), updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: DeleteClassificationKey :execrows
DELETE FROM classification_keys WHERE id = sqlc.arg('id');
