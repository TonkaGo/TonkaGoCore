-- name: InsertAsset :one
INSERT INTO assets (parent_id, filename, path, type, mime_type, size_bytes, checksum, storage_key, width, height, metadata, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: RestoreAsset :one
INSERT INTO assets (id, parent_id, filename, path, type, mime_type, size_bytes, checksum, storage_key, width, height, metadata, created_by)
OVERRIDING SYSTEM VALUE
SELECT rb.element_id, $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12
FROM recycle_bin rb
WHERE rb.id = sqlc.arg(bin_id)::bigint AND rb.element_kind = 'asset'
 AND rb.path = $3 AND rb.element_type = $4
 AND NOT EXISTS (SELECT 1 FROM recycle_bin other WHERE other.element_kind = rb.element_kind
                 AND other.element_id = rb.element_id AND other.id <> rb.id)
RETURNING *;

-- name: GetAssetByID :one
SELECT * FROM assets WHERE id = $1;

-- name: GetAssetByPath :one
SELECT * FROM assets WHERE path = $1;

-- name: ListAssetChildren :many
SELECT sqlc.embed(node),
       (SELECT count(*) FROM assets child WHERE child.parent_id = node.id) AS child_count
FROM assets node WHERE node.parent_id = $1
ORDER BY (type = 'folder') DESC, sort_index, filename;

-- name: ListRootAssets :many
SELECT sqlc.embed(node),
       (SELECT count(*) FROM assets child WHERE child.parent_id = node.id) AS child_count
FROM assets node WHERE node.parent_id IS NULL
ORDER BY (type = 'folder') DESC, sort_index, filename;

-- name: ReorderAsset :execrows
UPDATE assets SET sort_index = $2, updated_at = now()
WHERE id = $1 AND parent_id IS NOT DISTINCT FROM sqlc.narg('parent_id');

-- name: CountAssetChildren :one
SELECT count(*) FROM assets WHERE parent_id = $1;

-- name: UpdateAssetMetadata :one
UPDATE assets SET metadata = $2, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateAssetFile :one
UPDATE assets SET checksum = $2, storage_key = $3, size_bytes = $4, width = $5, height = $6, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteAsset :execrows
DELETE FROM assets WHERE id = $1;

-- name: DeleteAssetsByIDs :execrows
DELETE FROM assets WHERE id = ANY(sqlc.arg('ids')::bigint[]);

-- name: SearchAssets :many
SELECT * FROM assets
WHERE filename ILIKE sqlc.arg('pattern')::text OR path ILIKE sqlc.arg('pattern')::text
ORDER BY path, id LIMIT sqlc.arg('max_rows')::int OFFSET sqlc.arg('row_offset')::int;

-- name: SearchAssetGrid :many
SELECT * FROM assets
WHERE (sqlc.arg(term)::text = '' OR filename ILIKE sqlc.arg(term) OR path ILIKE sqlc.arg(term))
  AND (sqlc.arg(asset_type)::text = '' OR type = sqlc.arg(asset_type))
  AND (sqlc.narg(folder_id)::bigint IS NULL OR parent_id = sqlc.narg(folder_id))
  AND (sqlc.arg(tag_id)::bigint = 0 OR EXISTS (
    SELECT FROM element_tags et WHERE et.element_kind = 'asset' AND et.element_id = assets.id AND et.tag_id = sqlc.arg(tag_id)))
  AND (sqlc.arg(updated_from)::text = '' OR updated_at >= sqlc.arg(updated_from)::text::date)
  AND (sqlc.arg(updated_to)::text = '' OR updated_at < sqlc.arg(updated_to)::text::date + 1)
  AND (sqlc.arg(missing)::text = '' OR (type <> 'folder' AND NOT EXISTS (
    SELECT FROM jsonb_path_query(metadata -> sqlc.arg(missing)::text, '$.**') AS texts(entry)
    WHERE jsonb_typeof(texts.entry) = 'string' AND btrim(texts.entry #>> '{}') <> '')))
  AND (NOT sqlc.arg(duplicates)::bool OR (type <> 'folder' AND checksum <> '' AND EXISTS (
    SELECT FROM assets twin WHERE twin.type <> 'folder' AND twin.checksum = assets.checksum AND twin.id <> assets.id)))
  AND (sqlc.arg(license_to)::text = '' OR (type <> 'folder'
    AND metadata ->> 'license_until' BETWEEN sqlc.arg(license_from)::text AND sqlc.arg(license_to)::text))
ORDER BY
  CASE WHEN sqlc.arg(duplicates)::bool THEN checksum END ASC,
  CASE WHEN sqlc.arg(sort_column)::text = 'linked' THEN (type='folder') END ASC,
  CASE WHEN sqlc.arg(sort_column)::text = 'linked' AND sqlc.arg(sort_direction)::text = 'desc' THEN id IN (SELECT unnest(sqlc.arg(linked_ids)::bigint[])) END DESC,
  CASE WHEN sqlc.arg(sort_column)::text = 'linked' THEN id IN (SELECT unnest(sqlc.arg(linked_ids)::bigint[])) END ASC,
  CASE WHEN sqlc.arg(sort_column)::text = 'filename' AND sqlc.arg(sort_direction)::text = 'desc' THEN filename END DESC NULLS LAST,
  CASE WHEN sqlc.arg(sort_column)::text = 'filename' THEN filename END ASC NULLS LAST,
  CASE WHEN sqlc.arg(sort_column)::text = 'size' AND sqlc.arg(sort_direction)::text = 'desc' THEN size_bytes END DESC NULLS LAST,
  CASE WHEN sqlc.arg(sort_column)::text = 'size' THEN size_bytes END ASC NULLS LAST,
  CASE WHEN sqlc.arg(sort_column)::text = 'updated' AND sqlc.arg(sort_direction)::text = 'desc' THEN updated_at END DESC NULLS LAST,
  CASE WHEN sqlc.arg(sort_column)::text = 'updated' THEN updated_at END ASC NULLS LAST,
  CASE WHEN sqlc.narg(folder_id)::bigint IS NOT NULL THEN type = 'folder' END DESC,
  path ASC
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: CountAssetGrid :one
SELECT count(*) FROM assets
WHERE (sqlc.arg(term)::text = '' OR filename ILIKE sqlc.arg(term) OR path ILIKE sqlc.arg(term))
  AND (sqlc.arg(asset_type)::text = '' OR type = sqlc.arg(asset_type))
  AND (sqlc.narg(folder_id)::bigint IS NULL OR parent_id = sqlc.narg(folder_id))
  AND (sqlc.arg(tag_id)::bigint = 0 OR EXISTS (
    SELECT FROM element_tags et WHERE et.element_kind = 'asset' AND et.element_id = assets.id AND et.tag_id = sqlc.arg(tag_id)))
  AND (sqlc.arg(updated_from)::text = '' OR updated_at >= sqlc.arg(updated_from)::text::date)
  AND (sqlc.arg(updated_to)::text = '' OR updated_at < sqlc.arg(updated_to)::text::date + 1)
  AND (sqlc.arg(missing)::text = '' OR (type <> 'folder' AND NOT EXISTS (
    SELECT FROM jsonb_path_query(metadata -> sqlc.arg(missing)::text, '$.**') AS texts(entry)
    WHERE jsonb_typeof(texts.entry) = 'string' AND btrim(texts.entry #>> '{}') <> '')))
  AND (NOT sqlc.arg(duplicates)::bool OR (type <> 'folder' AND checksum <> '' AND EXISTS (
    SELECT FROM assets twin WHERE twin.type <> 'folder' AND twin.checksum = assets.checksum AND twin.id <> assets.id)))
  AND (sqlc.arg(license_to)::text = '' OR (type <> 'folder'
    AND metadata ->> 'license_until' BETWEEN sqlc.arg(license_from)::text AND sqlc.arg(license_to)::text));

-- name: RenameAsset :one
UPDATE assets SET filename = $2, path = $3, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: SetAssetLocked :one
UPDATE assets SET locked = $2, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: InsertAssetVersion :exec
INSERT INTO asset_versions (asset_id, version, kind, user_id, storage_key, checksum, size_bytes, width, height, metadata)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: ListAssetVersions :many
SELECT id, asset_id, version, kind, user_id, storage_key, checksum, size_bytes, width, height, metadata, created_at
FROM asset_versions WHERE asset_id = $1
ORDER BY version DESC;

-- name: DeleteAssetVersion :execrows
-- The newest version is the current file and stays. The bytes are removed
-- by the cleanup once nothing references them.
DELETE FROM asset_versions v
WHERE v.asset_id = $1 AND v.version = $2
  AND v.version < (SELECT MAX(m.version) FROM asset_versions m WHERE m.asset_id = $1);

-- name: AssetHasPublicReference :one
-- An asset is publicly downloadable when a published document
-- references it: a live editable (image, gallery, video, link or rich
-- text, nested bricks included) listed in the content reference index,
-- or a published asset link.
SELECT (
  EXISTS (
    SELECT 1 FROM content_references c JOIN documents d ON d.id = c.document_id
    WHERE c.scope = 'live' AND c.target_type = 'asset'
      AND c.target_id = sqlc.arg('asset_id')::bigint AND d.published
  )
  OR EXISTS (
    SELECT 1 FROM documents d
    WHERE d.link_asset_id = sqlc.arg('asset_id')::bigint AND d.type = 'link' AND d.published
  )
  OR EXISTS (
    SELECT 1 FROM documents d
    WHERE d.og_image_asset_id = sqlc.arg('asset_id')::bigint AND d.published
  )
)::boolean;

-- name: AssetOriginalLinked :one
-- A published document links the file itself: a link value or a link in
-- rich text (stored as "asset:<id>"), or a published asset link. Showing
-- it in an image or gallery field is not a link.
SELECT (
  EXISTS (
    SELECT 1 FROM content_references c
    JOIN documents d ON d.id = c.document_id AND d.published
    JOIN document_editables e ON e.document_id = c.document_id AND e.name = c.field_name
    WHERE c.scope = 'live' AND c.target_type = 'asset'
      AND c.target_id = sqlc.arg('asset_id')::bigint
      AND e.data::text ~ ('(asset:|/asset/)' || (sqlc.arg('asset_id')::bigint)::text || '([^0-9]|$)')
  )
  OR EXISTS (
    SELECT 1 FROM documents d
    WHERE d.link_asset_id = sqlc.arg('asset_id')::bigint AND d.type = 'link' AND d.published
  )
)::boolean;

-- name: AssetUsedByPublishedObject :one
-- A published object uses the asset in its live data (asset and
-- relation fields, field collections and all languages included).
SELECT EXISTS (
  SELECT 1 FROM object_live_relations l JOIN objects o ON o.id = l.source_id
  WHERE l.target_type = 'asset' AND l.target_id = sqlc.arg('asset_id')::bigint AND o.published
)::boolean;

-- name: AssetUsedByPublishedPage :one
-- A page may output the asset: it or one of its folders is the value of
-- a document property that a published page has or inherits, or the
-- folder is selected in live content (gallery of a folder).
WITH RECURSIVE chain AS (
  SELECT a.id, a.parent_id FROM assets a WHERE a.id = sqlc.arg('asset_id')::bigint AND a.type <> 'folder'
  UNION
  SELECT a.id, a.parent_id FROM assets a JOIN chain c ON a.id = c.parent_id
)
SELECT (EXISTS (
  SELECT 1 FROM chain
  JOIN content_references r ON r.target_type = 'asset' AND r.target_id = chain.id AND r.scope = 'live'
  JOIN documents d ON d.id = r.document_id AND d.published
  -- A direct reference makes the file public without a signature.
  WHERE chain.id <> sqlc.arg('asset_id')::bigint
) OR EXISTS (
  SELECT 1 FROM chain
  JOIN element_properties p ON p.element_kind = 'document' AND p.type = 'asset' AND trim(p.data) = chain.id::text
  JOIN documents d ON d.id = p.element_id
  WHERE d.published OR (p.inheritable AND EXISTS (
    SELECT 1 FROM documents below
    WHERE below.published AND starts_with(below.path, rtrim(d.path, '/') || '/')
  ))
))::boolean;

-- name: ListReferencedStorageKeys :many
-- Every storage key still referenced by the CMS (assets, their
-- versions, video renditions and posters) — the complement on disk
-- is orphaned and removable by the manual cleanup command.
SELECT storage_key FROM assets WHERE storage_key <> ''
UNION ALL SELECT storage_key FROM asset_versions WHERE storage_key <> ''
UNION ALL SELECT storage_key FROM video_renditions WHERE storage_key <> ''
UNION ALL SELECT poster_key FROM video_renditions WHERE poster_key <> '';

-- name: ListAssetIDs :many
SELECT id FROM assets ORDER BY id;

-- name: ListAssetIDsByType :many
SELECT id FROM assets WHERE type = $1 ORDER BY id;

-- name: ListAssetStats :many
-- Per-asset storage figures for the grid's size columns: current size,
-- all distinct stored versions, version count and video renditions.
-- Thumbnail caches are not in the database; the service adds them.
SELECT a.id, a.path, a.type,
  COALESCE(a.size_bytes, 0)::bigint AS size_bytes,
  GREATEST(COALESCE(v.size, 0), COALESCE(a.size_bytes, 0))::bigint AS versions_size,
  COALESCE(vc.cnt, 0)::bigint AS version_count,
  COALESCE(r.size, 0)::bigint AS renditions_size
FROM assets a
LEFT JOIN (
  SELECT asset_id, sum(size_bytes) AS size FROM (
    SELECT DISTINCT ON (asset_id, storage_key) asset_id, size_bytes
    FROM asset_versions ORDER BY asset_id, storage_key
  ) d GROUP BY asset_id
) v ON v.asset_id = a.id
LEFT JOIN (SELECT asset_id, count(*) AS cnt FROM asset_versions GROUP BY asset_id) vc ON vc.asset_id = a.id
LEFT JOIN (SELECT asset_id, sum(size_bytes) AS size FROM video_renditions GROUP BY asset_id) r ON r.asset_id = a.id;

-- name: AssetPathsByID :many
SELECT id, path FROM assets WHERE id = ANY(sqlc.arg(ids)::bigint[]);

-- name: ListAssetsByChecksum :many
SELECT * FROM assets
WHERE checksum = sqlc.arg(checksum)::text AND checksum <> '' AND type <> 'folder' AND id <> sqlc.arg(id)::bigint
ORDER BY path;

-- name: ListDuplicateAssets :many
-- Every file whose content another file has as well.
SELECT a.id, a.path, a.checksum::text AS checksum FROM assets a
WHERE a.type <> 'folder' AND a.checksum <> ''
  AND EXISTS (SELECT FROM assets b WHERE b.type <> 'folder' AND b.checksum = a.checksum AND b.id <> a.id);

-- name: ListDueLicenses :many
-- Files whose licence ended before today or ends until the given day and
-- that were not announced yet for this end and stage.
SELECT due.id, due.path, due.created_by, due.stage::text AS stage, due.license_until::text AS license_until
FROM (
  SELECT id, path, created_by, metadata ->> 'license_until' AS license_until,
    CASE WHEN metadata ->> 'license_until' < sqlc.arg(today)::text THEN 'expired' ELSE 'soon' END AS stage
  FROM assets
  WHERE type <> 'folder' AND metadata ->> 'license_until' BETWEEN '0001-01-01' AND sqlc.arg(until)::text
) AS due
WHERE NOT EXISTS (
  SELECT FROM asset_license_notices n
  WHERE n.asset_id = due.id AND n.stage = due.stage AND n.license_until = due.license_until)
ORDER BY due.license_until, due.path
LIMIT 500;

-- name: MarkLicenseNotice :exec
INSERT INTO asset_license_notices (asset_id, stage, license_until)
VALUES (sqlc.arg(asset_id), sqlc.arg(stage), sqlc.arg(license_until))
ON CONFLICT (asset_id, stage) DO UPDATE SET license_until = EXCLUDED.license_until, created_at = now();

-- name: FreeAssetNumber :one
-- The lowest free number of a file name in a folder: 1 is stem + ending,
-- 2 is stem + "-2" + ending and so on (see FreeObjectKeyNumber).
WITH siblings AS (
    SELECT filename, substr(filename, length(CAST(sqlc.arg('stem') AS text)) + 2,
        greatest(length(filename) - length(CAST(sqlc.arg('stem') AS text)) - 1 - length(CAST(sqlc.arg('ending') AS text)), 0)) AS suffix
    FROM assets
    WHERE (parent_id = CAST(sqlc.narg('parent_id') AS bigint)
            OR (CAST(sqlc.narg('parent_id') AS bigint) IS NULL AND parent_id IS NULL))
        AND (filename = CAST(sqlc.arg('stem') AS text) || CAST(sqlc.arg('ending') AS text)
            OR (starts_with(filename, CAST(sqlc.arg('stem') AS text) || '-')
                AND right(filename, length(CAST(sqlc.arg('ending') AS text))) = CAST(sqlc.arg('ending') AS text)))
), taken AS (
    SELECT CASE
        WHEN filename = CAST(sqlc.arg('stem') AS text) || CAST(sqlc.arg('ending') AS text) THEN 1
        WHEN suffix ~ '^([2-9]|[1-9][0-9]{1,17})$' THEN CAST(suffix AS bigint)
    END AS number
    FROM siblings
)
SELECT CAST(min(previous.number + 1) AS bigint) AS number
FROM (SELECT 0 AS number UNION ALL SELECT taken.number FROM taken) AS previous
WHERE NOT EXISTS (SELECT 1 FROM taken WHERE taken.number = previous.number + 1);
