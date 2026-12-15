-- Recycle bin: list, restore helpers, purge.

-- name: ListRecycleBin :many
SELECT rb.*, u.username FROM recycle_bin rb LEFT JOIN users u ON u.id = rb.deleted_by
ORDER BY rb.deleted_at DESC LIMIT 200;

-- name: GetRecycleBinEntry :one
SELECT rb.*, u.username FROM recycle_bin rb LEFT JOIN users u ON u.id = rb.deleted_by
WHERE rb.id = $1;

-- name: InsertRecycleBinEntry :one
INSERT INTO recycle_bin (element_kind, element_id, path, key_name, element_type, payload, deleted_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id;

-- name: DeleteRecycleBinEntry :execrows
DELETE FROM recycle_bin WHERE id = $1;

-- Path occupied? (any tree table)
-- name: PathOccupiedDocuments :many
SELECT id FROM documents WHERE path = $1;

-- name: PathOccupiedAssets :many
SELECT id FROM assets WHERE path = $1;

-- name: PathOccupiedObjects :many
SELECT id FROM objects WHERE path = $1;

-- name: ListRecycleBinExpired :many
SELECT rb.*, u.username FROM recycle_bin rb LEFT JOIN users u ON u.id = rb.deleted_by
WHERE rb.deleted_at < $1
ORDER BY rb.deleted_at ASC LIMIT 500;
