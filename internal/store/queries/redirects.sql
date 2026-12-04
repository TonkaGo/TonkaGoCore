-- Redirects: CRUD for the admin API and lookup for the public router.

-- name: CreateRedirect :one
INSERT INTO redirects (site_id, source, target, status_code)
VALUES ($1, $2, $3, $4)
RETURNING id, site_id, source, target, status_code, created_at, updated_at;

-- name: UpdateRedirect :one
UPDATE redirects
SET source = $2, target = $3, status_code = $4, updated_at = now()
WHERE id = $1
RETURNING id, site_id, source, target, status_code, created_at, updated_at;

-- name: DeleteRedirect :exec
DELETE FROM redirects WHERE id = $1;

-- name: ListRedirects :many
SELECT id, site_id, source, target, status_code, created_at, updated_at
FROM redirects
ORDER BY source;

-- name: FindRedirect :one
SELECT id, site_id, source, target, status_code, created_at, updated_at
FROM redirects
WHERE (site_id = $1 OR site_id IS NULL) AND source = $2
ORDER BY site_id NULLS LAST
LIMIT 1;

-- name: DeleteRedirectsBySite :exec
DELETE FROM redirects WHERE site_id = $1;
