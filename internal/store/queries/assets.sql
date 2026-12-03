-- name: InsertAsset :one
INSERT INTO assets (parent_id, filename, path, type, mime_type, size_bytes, checksum, storage_key, width, height, metadata, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING id, parent_id, filename, path, type, mime_type, size_bytes, checksum, storage_key, width, height, metadata, created_by, created_at, updated_at;

-- name: GetAssetByID :one
SELECT id, parent_id, filename, path, type, mime_type, size_bytes, checksum, storage_key, width, height, metadata, created_by, created_at, updated_at
FROM assets WHERE id = $1;

-- name: GetAssetByPath :one
SELECT id, parent_id, filename, path, type, mime_type, size_bytes, checksum, storage_key, width, height, metadata, created_by, created_at, updated_at
FROM assets WHERE path = $1;

-- name: ListAssetChildren :many
SELECT id, parent_id, filename, path, type, mime_type, size_bytes, checksum, storage_key, width, height, metadata, created_by, created_at, updated_at
FROM assets WHERE parent_id = $1
ORDER BY type DESC, filename;

-- name: ListRootAssets :many
SELECT id, parent_id, filename, path, type, mime_type, size_bytes, checksum, storage_key, width, height, metadata, created_by, created_at, updated_at
FROM assets WHERE parent_id IS NULL
ORDER BY type DESC, filename;

-- name: CountAssetChildren :one
SELECT count(*) FROM assets WHERE parent_id = $1;

-- name: UpdateAssetMetadata :one
UPDATE assets SET metadata = $2, updated_at = now()
WHERE id = $1
RETURNING id, parent_id, filename, path, type, mime_type, size_bytes, checksum, storage_key, width, height, metadata, created_by, created_at, updated_at;

-- name: UpdateAssetFile :one
UPDATE assets SET checksum = $2, storage_key = $3, size_bytes = $4, width = $5, height = $6, updated_at = now()
WHERE id = $1
RETURNING id, parent_id, filename, path, type, mime_type, size_bytes, checksum, storage_key, width, height, metadata, created_by, created_at, updated_at;

-- name: DeleteAsset :execrows
DELETE FROM assets WHERE id = $1;

-- name: SearchAssets :many
SELECT id, parent_id, filename, path, type, mime_type, size_bytes, checksum, storage_key, width, height, metadata, created_by, created_at, updated_at
FROM assets
WHERE filename ILIKE $1 OR path ILIKE $1
ORDER BY path LIMIT 20;

-- name: InsertAssetVersion :exec
INSERT INTO asset_versions (asset_id, version, kind, user_id, storage_key, checksum, size_bytes, width, height, metadata)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: ListAssetVersions :many
SELECT id, asset_id, version, kind, user_id, storage_key, checksum, size_bytes, width, height, metadata, created_at
FROM asset_versions WHERE asset_id = $1
ORDER BY version DESC;
