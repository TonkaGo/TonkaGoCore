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

-- name: SearchSelectorElements :many
SELECT 'asset'::text AS kind, a.id, a.path, a.filename AS title, a.type,
       ''::text AS class_key, ''::text AS class_name, false AS published
FROM assets a
WHERE sqlc.arg(kind)::text = 'asset'
  AND (a.filename ILIKE sqlc.arg(pattern)::text OR a.path ILIKE sqlc.arg(pattern)::text)
  AND (cardinality(sqlc.arg(types)::text[]) = 0 OR a.type = ANY(sqlc.arg(types)::text[]))
UNION ALL
SELECT 'document'::text, d.id, d.path, d.key, d.type,
       ''::text, ''::text, d.published
FROM documents d
WHERE sqlc.arg(kind)::text = 'document'
  AND (d.key ILIKE sqlc.arg(pattern)::text OR d.path ILIKE sqlc.arg(pattern)::text OR d.seo_title ILIKE sqlc.arg(pattern)::text)
  AND (cardinality(sqlc.arg(types)::text[]) = 0 OR d.type = ANY(sqlc.arg(types)::text[]))
UNION ALL
SELECT 'object'::text, o.id, o.path, o.key, o.type,
       COALESCE(c.key, ''), COALESCE(c.name, ''), o.published
FROM objects o LEFT JOIN object_classes c ON c.id = o.class_id
WHERE sqlc.arg(kind)::text = 'object'
  AND (o.key ILIKE sqlc.arg(pattern)::text OR o.path ILIKE sqlc.arg(pattern)::text)
  AND (cardinality(sqlc.arg(types)::text[]) = 0 OR o.type = ANY(sqlc.arg(types)::text[]))
  AND (cardinality(sqlc.arg(classes)::text[]) = 0
       OR c.key = ANY(sqlc.arg(classes)::text[]) OR c.name = ANY(sqlc.arg(classes)::text[]))
ORDER BY path
LIMIT sqlc.arg(max_rows)::int OFFSET sqlc.arg(row_offset)::int;
