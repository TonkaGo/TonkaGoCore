-- name: MoveObject :one
UPDATE objects SET parent_id = sqlc.arg('parent_id'), path = sqlc.arg('new_path'), updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: MoveObjectSubtree :execrows
UPDATE objects
SET path = sqlc.arg('new_path') || substr(path, length(sqlc.arg('old_path')::text) + 1)
WHERE path LIKE sqlc.arg('old_pattern')::text || '/%' ESCAPE '\' AND id <> sqlc.arg('id');

-- name: MoveAsset :one
UPDATE assets SET parent_id = sqlc.arg('parent_id'), path = sqlc.arg('new_path'), updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: MoveAssetSubtree :execrows
UPDATE assets
SET path = sqlc.arg('new_path') || substr(path, length(sqlc.arg('old_path')::text) + 1)
WHERE path LIKE sqlc.arg('old_pattern')::text || '/%' ESCAPE '\' AND id <> sqlc.arg('id');

-- name: MoveDocument :one
UPDATE documents SET parent_id = sqlc.arg('parent_id'), path = sqlc.arg('new_path'), updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: MoveDocumentSubtree :execrows
UPDATE documents
SET path = sqlc.arg('new_path') || substr(path, length(sqlc.arg('old_path')::text) + 1)
WHERE path LIKE sqlc.arg('old_pattern')::text || '/%' ESCAPE '\' AND id <> sqlc.arg('id');

-- name: RenameObjectSubtree :execrows
UPDATE objects
SET path = sqlc.arg('new_path') || substr(path, length(sqlc.arg('old_path')::text) + 1)
WHERE path LIKE sqlc.arg('old_pattern')::text || '/%' ESCAPE '\';
