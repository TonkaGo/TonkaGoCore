-- name: QuickSearchDocuments :many
SELECT id, path, seo_title, published FROM documents
WHERE key ILIKE sqlc.arg('pattern')::text
   OR path ILIKE sqlc.arg('pattern')::text
   OR seo_title ILIKE sqlc.arg('pattern')::text
ORDER BY path, id LIMIT sqlc.arg('max_rows')::int OFFSET sqlc.arg('row_offset')::int;

-- name: QuickSearchAssets :many
SELECT id, path, filename FROM assets
WHERE filename ILIKE sqlc.arg('pattern')::text
   OR path ILIKE sqlc.arg('pattern')::text
ORDER BY path, id LIMIT sqlc.arg('max_rows')::int OFFSET sqlc.arg('row_offset')::int;

-- name: QuickSearchObjects :many
-- Password-typed fields hold hashes that every read redacts: they
-- are removed before the data is matched.
SELECT id, path, key, published FROM objects
WHERE key ILIKE sqlc.arg('pattern')::text
   OR path ILIKE sqlc.arg('pattern')::text
   OR (data - COALESCE((
        SELECT array_agg(f ->> 'name') FROM object_classes c,
          jsonb_array_elements(COALESCE(c.definition -> 'fields', '[]'::jsonb)) f
        WHERE c.id = objects.class_id AND f ->> 'type' = 'password'
      ), '{}'::text[]))::text ILIKE sqlc.arg('pattern')::text
ORDER BY path, id LIMIT sqlc.arg('max_rows')::int OFFSET sqlc.arg('row_offset')::int;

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

-- name: CurrentSearchPaths :many
SELECT 'document'::text AS kind, id, path FROM documents WHERE id = ANY(sqlc.arg(document_ids)::bigint[])
UNION ALL
SELECT 'asset'::text, id, path FROM assets WHERE id = ANY(sqlc.arg(asset_ids)::bigint[])
UNION ALL
SELECT 'object'::text, id, path FROM objects WHERE id = ANY(sqlc.arg(object_ids)::bigint[]);

-- name: PublicSearchPages :many
SELECT id, path FROM documents
WHERE id = ANY(sqlc.arg(document_ids)::bigint[]) AND published AND type IN ('document', 'link');
