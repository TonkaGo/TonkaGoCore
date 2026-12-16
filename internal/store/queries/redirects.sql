-- Redirects: CRUD for the admin API, the public lookup engine and the
-- CSV import/export (ReferenceCMS-style: types, priority, regex,
-- passthrough, active flag, expiry).

-- name: CreateRedirect :one
INSERT INTO redirects (site_id, source, target, status_code, source_type, target_site_id, priority, is_regex, passthrough, active, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING id, site_id, source, target, status_code, created_at, updated_at, source_type, target_site_id, priority, is_regex, passthrough, active, expires_at;

-- name: UpdateRedirect :one
UPDATE redirects
SET site_id = $2, source = $3, target = $4, status_code = $5, source_type = $6,
    target_site_id = $7, priority = $8, is_regex = $9, passthrough = $10,
    active = $11, expires_at = $12, updated_at = now()
WHERE id = $1
RETURNING id, site_id, source, target, status_code, created_at, updated_at, source_type, target_site_id, priority, is_regex, passthrough, active, expires_at;

-- name: DeleteRedirect :exec
DELETE FROM redirects WHERE id = $1;

-- name: ListRedirects :many
SELECT id, site_id, source, target, status_code, created_at, updated_at, source_type, target_site_id, priority, is_regex, passthrough, active, expires_at
FROM redirects
ORDER BY priority DESC, source, id;

-- name: FindRedirectCandidates :many
-- Active candidates of a site (site-specific and global), highest
-- priority first; the resolver evaluates exact, then regex matches.
SELECT id, site_id, source, target, status_code, created_at, updated_at, source_type, target_site_id, priority, is_regex, passthrough, active, expires_at
FROM redirects
WHERE active
  AND (expires_at IS NULL OR expires_at > now())
  AND (site_id = $1 OR site_id IS NULL)
ORDER BY priority DESC, id;

-- name: DeleteExpiredRedirects :many
DELETE FROM redirects
WHERE active
  AND expires_at IS NOT NULL
  AND expires_at <= now()
RETURNING id;

-- name: RedirectExists :one
SELECT EXISTS(SELECT 1 FROM redirects WHERE id = $1) AS "exists";

-- name: UpsertRedirectImport :one
-- CSV import: update the row with the given id, else create it.
INSERT INTO redirects (id, site_id, source, target, status_code, source_type, target_site_id, priority, is_regex, passthrough, active, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
ON CONFLICT (id) DO UPDATE SET
    site_id = EXCLUDED.site_id,
    source = EXCLUDED.source,
    target = EXCLUDED.target,
    status_code = EXCLUDED.status_code,
    source_type = EXCLUDED.source_type,
    target_site_id = EXCLUDED.target_site_id,
    priority = EXCLUDED.priority,
    is_regex = EXCLUDED.is_regex,
    passthrough = EXCLUDED.passthrough,
    active = EXCLUDED.active,
    expires_at = EXCLUDED.expires_at,
    updated_at = now()
RETURNING id, site_id, source, target, status_code, created_at, updated_at, source_type, target_site_id, priority, is_regex, passthrough, active, expires_at;
