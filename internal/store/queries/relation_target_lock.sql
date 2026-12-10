-- name: LockRelationTarget :exec
SELECT pg_advisory_xact_lock($1::bigint);

-- name: TryLockRelationTarget :one
SELECT pg_try_advisory_xact_lock($1::bigint);
