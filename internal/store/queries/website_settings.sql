-- Website settings: CRUD for the admin API, lookup for the resolver
-- (site row first, then the global one).

-- name: CreateWebsiteSetting :one
INSERT INTO website_settings (site_id, name, type, language, value)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, site_id, name, type, language, value, created_at, updated_at;

-- name: UpdateWebsiteSetting :one
UPDATE website_settings
SET site_id = $2, name = $3, type = $4, language = $5, value = $6, updated_at = now()
WHERE id = $1
RETURNING id, site_id, name, type, language, value, created_at, updated_at;

-- name: DeleteWebsiteSetting :exec
DELETE FROM website_settings WHERE id = $1;

-- name: ListWebsiteSettings :many
SELECT id, site_id, name, type, language, value, created_at, updated_at
FROM website_settings
WHERE (sqlc.narg('site_id')::bigint IS NULL AND site_id IS NULL)
   OR (sqlc.narg('site_id')::bigint IS NOT NULL AND (site_id = sqlc.narg('site_id')::bigint OR site_id IS NULL))
ORDER BY name, language NULLS LAST;

-- name: FindWebsiteSettingExact :one
-- Exact scope only (site + name + language, no fallback): duplicate check.
SELECT id, site_id, name, type, language, value, created_at, updated_at
FROM website_settings
WHERE site_id IS NOT DISTINCT FROM sqlc.narg('site_id')::bigint
  AND name = sqlc.arg('name')
  AND COALESCE(language, '') = sqlc.arg('language')::text
LIMIT 1;

-- name: FindWebsiteSetting :one
-- Site row wins over the global one (site scoping).
SELECT id, site_id, name, type, language, value, created_at, updated_at
FROM website_settings
WHERE name = $2
  AND (language IS NULL OR language = '' OR language = $3)
  AND (site_id = $1 OR site_id IS NULL)
ORDER BY site_id NULLS LAST, language NULLS LAST
LIMIT 1;
