-- name: GetElementLock :one
SELECT * FROM element_locks
WHERE element_kind = $1 AND element_id = $2;

-- name: UpsertElementLock :one
INSERT INTO element_locks (element_kind, element_id, user_id, locked_at, expires_at)
VALUES ($1, $2, $3, now(), now() + make_interval(mins => $4::int))
ON CONFLICT (element_kind, element_id)
DO UPDATE SET user_id = $3, locked_at = now(), expires_at = now() + make_interval(mins => $4::int)
WHERE sqlc.arg(takeover)::boolean OR element_locks.user_id = $3 OR element_locks.expires_at < now()
RETURNING *;

-- name: DeleteElementLock :execrows
DELETE FROM element_locks
WHERE element_kind = $1 AND element_id = $2 AND user_id = $3;

-- name: DocumentEditorForUpdate :one
SELECT user_id FROM element_locks
WHERE element_kind = 'document' AND element_id = $1 AND expires_at > clock_timestamp()
FOR UPDATE;

-- name: DeleteLocksForElement :execrows
DELETE FROM element_locks
WHERE element_kind = $1 AND element_id = $2;

-- name: DeleteExpiredLocks :execrows
DELETE FROM element_locks
WHERE expires_at < now();

-- name: HasForeignEditor :one
SELECT EXISTS (
 SELECT FROM element_locks WHERE element_kind = $1 AND element_id = ANY(sqlc.arg(ids)::bigint[])
 AND user_id <> sqlc.arg(writer)::bigint AND expires_at > now()
);
