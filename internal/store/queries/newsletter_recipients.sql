-- name: ListNewsletterCandidateObjects :many
SELECT id, path, data, published
FROM objects
WHERE type = 'object'
  AND class_id = sqlc.arg(class_id)
  AND (sqlc.narg(published)::boolean IS NULL OR published = sqlc.narg(published)::boolean)
  AND data @> sqlc.arg(data_filter)::jsonb
ORDER BY id;

-- name: ListConfirmedNewsletterConsents :many
SELECT id, email
FROM newsletter_consents
WHERE site_id = sqlc.arg(site_id) AND status = 'confirmed'
ORDER BY id;
