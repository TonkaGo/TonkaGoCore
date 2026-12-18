-- name: CountAppliedVersions :one
SELECT count(*) FROM versions
WHERE element_type = $1 AND element_id = $2 AND version_number > 0;

-- name: InsertVersion :one
INSERT INTO versions (element_type, element_id, version_number, kind,
                      user_id, actor_kind, note, restored_from, schema_version,
                      content_hash, snapshot, pinned)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING id, element_type, element_id, version_number, kind,
          user_id, note, restored_from, schema_version, content_hash,
          snapshot, pinned, created_at, actor_kind;

-- name: GetLatestVersionNumber :one
SELECT COALESCE(MAX(version_number), 0)::bigint FROM versions
WHERE element_type = $1 AND element_id = $2;

-- name: GetLatestVersion :one
SELECT v.id, v.element_type, v.element_id, v.version_number, v.kind,
       v.user_id, v.note, v.restored_from, v.schema_version, v.content_hash,
       v.snapshot, v.pinned, v.created_at, v.actor_kind
FROM versions v
WHERE v.element_type = $1 AND v.element_id = $2
  AND v.version_number = (SELECT MAX(m.version_number) FROM versions m
                          WHERE m.element_type = $1 AND m.element_id = $2);

-- name: GetVersion :one
SELECT id, element_type, element_id, version_number, kind,
       user_id, note, restored_from, schema_version, content_hash,
       snapshot, pinned, created_at, actor_kind
FROM versions
WHERE element_type = $1 AND element_id = $2 AND version_number = $3;

-- name: ListVersions :many
SELECT id, element_type, element_id, version_number, kind,
       user_id, note, restored_from, schema_version, content_hash,
       snapshot, pinned, created_at, actor_kind
FROM versions
WHERE element_type = $1 AND element_id = $2
ORDER BY version_number DESC;

-- name: ListVersionsForCleanup :many
SELECT version_number, kind, pinned, created_at, content_hash
FROM versions
WHERE element_type = $1 AND element_id = $2
ORDER BY version_number DESC;

-- name: DeleteVersions :execrows
DELETE FROM versions
WHERE element_type = $1 AND element_id = $2 AND version_number = ANY($3::int[]);

-- name: DeleteVersion :execrows
-- One version on request of a user. The newest version (working state and
-- conflict check), the newest published one, pinned versions and versions
-- a schedule waits for stay.
DELETE FROM versions v
WHERE v.element_type = $1 AND v.element_id = $2 AND v.version_number = $3
  AND NOT v.pinned
  AND v.version_number < (SELECT MAX(m.version_number) FROM versions m
                          WHERE m.element_type = $1 AND m.element_id = $2)
  AND v.version_number IS DISTINCT FROM (SELECT MAX(p.version_number) FROM versions p
                          WHERE p.element_type = $1 AND p.element_id = $2 AND p.kind = 'publish')
  AND NOT EXISTS (SELECT 1 FROM element_schedules s
                  WHERE s.element_kind = $1 AND s.element_id = $2
                    AND s.version_number = $3 AND s.executed_at IS NULL);

-- name: DeleteAllVersions :execrows
DELETE FROM versions
WHERE element_type = $1 AND element_id = $2;

-- name: UpsertDraft :exec
INSERT INTO version_drafts (element_type, element_id, user_id, base_version, snapshot, updated_at)
VALUES ($1, $2, $3, $4, $5, now())
ON CONFLICT (element_type, element_id, user_id)
DO UPDATE SET base_version = EXCLUDED.base_version,
              snapshot = EXCLUDED.snapshot,
              updated_at = now();

-- name: GetDraft :one
SELECT element_type, element_id, user_id, base_version, snapshot, updated_at
FROM version_drafts
WHERE element_type = $1 AND element_id = $2 AND user_id = $3;

-- name: DeleteDraft :execrows
DELETE FROM version_drafts
WHERE element_type = $1 AND element_id = $2 AND user_id = $3;

-- name: DeleteDraftBefore :execrows
DELETE FROM version_drafts
WHERE element_type = $1 AND element_id = $2 AND user_id = $3
  AND updated_at <= $4;

-- name: DeleteDraftsForElement :execrows
DELETE FROM version_drafts
WHERE element_type = $1 AND element_id = $2;

-- name: DeleteStaleDrafts :execrows
DELETE FROM version_drafts
WHERE updated_at < now() - make_interval(days => $1::int);

-- name: ListVersionedElements :many
SELECT DISTINCT element_type, element_id FROM versions
ORDER BY element_type, element_id;
