-- name: CreateShareLink :one
-- The active-link cap is enforced inside the insert: the row is written
-- only while the element has fewer than max_active non-expired links, so
-- parallel create requests cannot exceed the cap (no row returned when
-- the cap is reached, which the caller maps to a conflict).
INSERT INTO share_links (token_hash, document_id, asset_id, label, password_hash, created_by, expires_at)
SELECT sqlc.arg(token_hash), sqlc.narg(document_id), sqlc.narg(asset_id), sqlc.arg(label), sqlc.arg(password_hash), sqlc.arg(created_by), sqlc.arg(expires_at)
WHERE (
  SELECT count(*) FROM share_links l
  WHERE (l.document_id = sqlc.narg(document_id)::bigint OR l.asset_id = sqlc.narg(asset_id)::bigint)
    AND l.expires_at > now()
) < sqlc.arg(max_active)::int
RETURNING id, created_at, (SELECT u.username FROM users u WHERE u.id = share_links.created_by)::text AS created_by_name;

-- name: ListShareLinks :many
SELECT l.*, u.username AS created_by_name FROM share_links l
JOIN users u ON u.id = l.created_by
WHERE (l.document_id = sqlc.narg(document_id)::bigint OR l.asset_id = sqlc.narg(asset_id)::bigint) AND l.expires_at > now()
ORDER BY l.expires_at, l.id;

-- name: GetShareLink :one
SELECT * FROM share_links WHERE id = sqlc.arg(id) AND expires_at > now();

-- name: GetShareLinkByToken :one
SELECT * FROM share_links WHERE token_hash = sqlc.arg(token_hash) AND expires_at > now();

-- name: TouchShareLink :exec
UPDATE share_links SET uses = uses + 1, last_used_at = now() WHERE id = sqlc.arg(id);

-- name: DeleteShareLink :execrows
DELETE FROM share_links WHERE id = sqlc.arg(id);

-- name: DeleteExpiredShareLinks :execrows
DELETE FROM share_links WHERE expires_at <= now();
