-- name: QuickSearchDocuments :many
SELECT * FROM documents
WHERE key ILIKE sqlc.arg('pattern')::text
   OR path ILIKE sqlc.arg('pattern')::text
   OR seo_title ILIKE sqlc.arg('pattern')::text
ORDER BY path LIMIT sqlc.arg('max_rows')::int;

-- name: QuickSearchAssets :many
SELECT * FROM assets
WHERE filename ILIKE sqlc.arg('pattern')::text
   OR path ILIKE sqlc.arg('pattern')::text
ORDER BY path LIMIT sqlc.arg('max_rows')::int;

-- name: QuickSearchObjects :many
SELECT * FROM objects
WHERE key ILIKE sqlc.arg('pattern')::text
   OR path ILIKE sqlc.arg('pattern')::text
   OR data::text ILIKE sqlc.arg('pattern')::text
ORDER BY path LIMIT sqlc.arg('max_rows')::int;
