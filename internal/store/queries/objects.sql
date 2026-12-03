-- name: CreateObjectClass :one
INSERT INTO object_classes (name, definition)
VALUES ($1, $2)
RETURNING id, name, definition, created_at, updated_at;

-- name: GetObjectClassByName :one
SELECT id, name, definition, created_at, updated_at
FROM object_classes WHERE name = $1;

-- name: GetObjectClass :one
SELECT id, name, definition, created_at, updated_at
FROM object_classes WHERE id = $1;

-- name: ListObjectClasses :many
SELECT id, name, definition, created_at, updated_at
FROM object_classes ORDER BY name;

-- name: UpdateObjectClass :one
UPDATE object_classes SET definition = $2, updated_at = now()
WHERE id = $1
RETURNING id, name, definition, created_at, updated_at;

-- name: DeleteObjectClass :execrows
DELETE FROM object_classes WHERE id = $1;

-- name: CountObjectsOfClass :one
SELECT count(*) FROM objects WHERE class_id = $1;

-- name: InsertObject :one
INSERT INTO objects (parent_id, key, path, type, class_id, published, data, sort_index, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, parent_id, key, path, type, class_id, published, data,
          sort_index, created_by, created_at, updated_at;

-- name: GetObjectByPath :one
SELECT id, parent_id, key, path, type, class_id, published, data,
       sort_index, created_by, created_at, updated_at
FROM objects WHERE path = $1;

-- name: GetObjectByID :one
SELECT id, parent_id, key, path, type, class_id, published, data,
       sort_index, created_by, created_at, updated_at
FROM objects WHERE id = $1;

-- name: ListObjectChildren :many
SELECT id, parent_id, key, path, type, class_id, published, data,
       sort_index, created_by, created_at, updated_at
FROM objects WHERE parent_id = $1
ORDER BY sort_index, key;

-- name: ListRootObjects :many
SELECT id, parent_id, key, path, type, class_id, published, data,
       sort_index, created_by, created_at, updated_at
FROM objects WHERE parent_id IS NULL
ORDER BY sort_index, key;

-- name: CountObjectChildren :one
SELECT count(*) FROM objects WHERE parent_id = $1;

-- name: UpdateObjectContent :one
UPDATE objects SET data = $2, published = $3, updated_at = now()
WHERE id = $1
RETURNING id, parent_id, key, path, type, class_id, published, data,
          sort_index, created_by, created_at, updated_at;

-- name: DeleteObject :execrows
DELETE FROM objects WHERE id = $1;

-- name: LockObjectForUpdate :one
SELECT id, parent_id, key, path, type, class_id, published, data,
       sort_index, created_by, created_at, updated_at
FROM objects WHERE id = $1
FOR UPDATE;

-- name: SearchObjectClasses :many
SELECT id, name, definition, created_at, updated_at
FROM object_classes
WHERE name ILIKE $1
ORDER BY name LIMIT 20;

-- name: SearchObjects :many
SELECT id, parent_id, key, path, type, class_id, published, data,
       sort_index, created_by, created_at, updated_at
FROM objects
WHERE key ILIKE $1 OR path ILIKE $1
ORDER BY path LIMIT 20;

-- name: MigrateRenameObjectField :execrows
UPDATE objects
SET data = jsonb_set(data - sqlc.arg('old_name')::text, ARRAY[sqlc.arg('new_name')]::text[], data -> sqlc.arg('old_name')::text)
WHERE class_id = sqlc.arg('class_id') AND data ? sqlc.arg('old_name')::text;

-- name: MigrateWrapObjectField :execrows
UPDATE objects
SET data = jsonb_set(data, ARRAY[sqlc.arg('new_name')]::text[], jsonb_build_array(data -> sqlc.arg('old_name')::text))
WHERE class_id = sqlc.arg('class_id') AND data ? sqlc.arg('old_name')::text
  AND jsonb_typeof(data -> sqlc.arg('old_name')::text) <> 'array';

-- name: MigrateDropObjectField :execrows
UPDATE objects
SET data = data - sqlc.arg('old_name')::text
WHERE class_id = sqlc.arg('class_id') AND data ? sqlc.arg('old_name')::text;
