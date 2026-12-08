-- name: CreateObjectClass :one
INSERT INTO object_classes (key, name, group_name, definition)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetObjectClassByName :one
SELECT * FROM object_classes WHERE name = $1;

-- name: GetObjectClassByKey :one
SELECT * FROM object_classes WHERE key = $1;

-- name: GetObjectClass :one
SELECT * FROM object_classes WHERE id = $1;

-- name: ListObjectClasses :many
SELECT * FROM object_classes ORDER BY group_name, name;

-- name: UpdateObjectClass :one
UPDATE object_classes SET definition = $2, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteObjectClass :execrows
DELETE FROM object_classes WHERE id = $1;

-- name: CountObjectsOfClass :one
SELECT count(*) FROM objects WHERE class_id = $1;

-- name: InsertObject :one
INSERT INTO objects (parent_id, key, path, type, class_id, published, data, sort_index, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetObjectByPath :one
SELECT * FROM objects WHERE path = $1;

-- name: GetObjectByID :one
SELECT * FROM objects WHERE id = $1;

-- name: ListObjectChildren :many
SELECT * FROM objects WHERE parent_id = $1
ORDER BY sort_index, key;

-- name: ListRootObjects :many
SELECT * FROM objects WHERE parent_id IS NULL
ORDER BY sort_index, key;

-- name: CountObjectChildren :one
SELECT count(*) FROM objects WHERE parent_id = $1;

-- name: CountObjectKey :one
SELECT count(*) FROM objects
WHERE key = sqlc.arg('key') AND parent_id IS NOT DISTINCT FROM CAST(sqlc.narg('parent_id') AS bigint);

-- name: UpdateObjectContent :one
UPDATE objects SET data = $2, published = $3, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteObject :execrows
DELETE FROM objects WHERE id = $1;

-- name: LockObjectForUpdate :one
SELECT * FROM objects WHERE id = $1
FOR UPDATE;

-- name: SearchObjectClasses :many
SELECT * FROM object_classes
WHERE name ILIKE $1
ORDER BY name LIMIT 20;

-- name: SearchObjects :many
SELECT * FROM objects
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

-- name: MigrateWrapLocalizedObjectField :execrows
UPDATE objects
SET data = jsonb_set(
  data,
  ARRAY[sqlc.arg('field_name')::text],
  COALESCE(
    (
      SELECT jsonb_object_agg(
        language,
        CASE WHEN jsonb_typeof(value) = 'array' THEN value ELSE jsonb_build_array(value) END
      )
      FROM jsonb_each(data -> sqlc.arg('field_name')::text) AS localized_values(language, value)
    ),
    '{}'::jsonb
  )
)
WHERE class_id = sqlc.arg('class_id')
  AND jsonb_typeof(data -> sqlc.arg('field_name')::text) = 'object';

-- name: MigrateDropObjectField :execrows
UPDATE objects
SET data = data - sqlc.arg('old_name')::text
WHERE class_id = sqlc.arg('class_id') AND data ? sqlc.arg('old_name')::text;

-- name: MigrateLocalizeObjectField :execrows
UPDATE objects
SET data = jsonb_set(
  data,
  ARRAY[sqlc.arg('field_name')::text],
  jsonb_build_object(sqlc.arg('language')::text, data -> sqlc.arg('field_name')::text)
)
WHERE class_id = sqlc.arg('class_id')
  AND data ? sqlc.arg('field_name')::text
  AND jsonb_typeof(data -> sqlc.arg('field_name')::text) IS DISTINCT FROM 'object';

-- name: MigrateUnlocalizeObjectField :execrows
UPDATE objects
SET data = jsonb_set(
  data,
  ARRAY[sqlc.arg('field_name')::text],
  COALESCE(data -> sqlc.arg('field_name')::text -> sqlc.arg('language')::text, 'null'::jsonb)
)
WHERE class_id = sqlc.arg('class_id')
  AND jsonb_typeof(data -> sqlc.arg('field_name')::text) = 'object';
