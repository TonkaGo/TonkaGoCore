-- name: ListStudioInheritanceNodes :many
SELECT o.id, o.parent_id, c.id AS class_id, o.path, o.inherit_parent
FROM objects o JOIN object_classes c ON c.id = o.class_id
WHERE o.type = 'object' AND (sqlc.arg('class_key')::text = '' OR c.key = sqlc.arg('class_key')::text);

-- name: HasInvalidStudioInheritanceData :one
WITH inputs AS (
    SELECT o.class_id, COALESCE(v.snapshot, o.data) AS working
    FROM objects o
    LEFT JOIN LATERAL (
        SELECT snapshot FROM versions WHERE element_type = 'object' AND element_id = o.id
        ORDER BY version_number DESC LIMIT 1
    ) v ON true
    WHERE o.id = ANY(sqlc.arg('object_ids')::bigint[])
)
SELECT EXISTS (
    SELECT 1 FROM inputs i WHERE jsonb_typeof(i.working) <> 'object' OR EXISTS (
        SELECT 1 FROM jsonb_array_elements_text(
            COALESCE(sqlc.arg('localized_fields')::jsonb -> i.class_id::text, '[]'::jsonb)
        ) f(name)
        WHERE i.working ? f.name AND jsonb_typeof(i.working -> f.name) NOT IN ('object', 'null')
    )
)::boolean;

-- name: StudioObjectCandidateIDs :many
-- Superset of the final grid matches for scoped listings (search text
-- and/or parent folder): an object qualifies when its own key, path
-- or working data (latest version snapshot, else stored data)
-- matches, or any path ancestor's does — inherited values resolve
-- from ancestors, so their matches must enter the candidate set.
-- Rights, validity and exact filtering still run afterwards.
-- Linear: the matches are found once, their descendants follow
-- parent_id (no correlated path comparison per row pair).
WITH RECURSIVE working AS (
    SELECT o.id, o.key, o.path, o.data,
           COALESCE(v.snapshot, o.data) AS work
    FROM objects o
    JOIN object_classes c ON c.id = o.class_id
    LEFT JOIN LATERAL (
        SELECT snapshot FROM versions
        WHERE element_type = 'object' AND element_id = o.id
        ORDER BY version_number DESC LIMIT 1
    ) v ON true
    WHERE o.type = 'object'
      AND (sqlc.arg('class_key')::text = '' OR c.key = sqlc.arg('class_key')::text)
      AND (NOT sqlc.arg('has_published')::boolean OR o.published = sqlc.arg('published')::boolean)
      AND (sqlc.arg('parent_path')::text = '' OR position(sqlc.arg('parent_path')::text || '/' IN o.path) = 1)
),
matched AS (
    SELECT w.id FROM working w
    WHERE sqlc.arg('query')::text <> ''
      AND (w.key ILIKE '%' || sqlc.arg('query')::text || '%'
        OR w.path ILIKE '%' || sqlc.arg('query')::text || '%'
        OR w.work::text ILIKE '%' || sqlc.arg('query')::text || '%')
),
descendants(id) AS (
    SELECT id FROM matched
    UNION
    SELECT o.id FROM objects o JOIN descendants d ON o.parent_id = d.id
)
SELECT w.id FROM working w
WHERE sqlc.arg('query')::text = ''
   OR w.id IN (SELECT id FROM descendants);

-- name: ListStudioInheritanceNodesForIDs :many
-- Node graph restricted to the candidates and their parent chains
-- (recursive), so scoped listings never load the whole class.
WITH RECURSIVE chain(id, parent_id) AS (
    SELECT id, parent_id FROM objects WHERE id = ANY(sqlc.arg('object_ids')::bigint[])
    UNION
    SELECT o.id, o.parent_id FROM objects o JOIN chain c ON o.id = c.parent_id
)
SELECT o.id, o.parent_id, c.id AS class_id, o.path, o.inherit_parent
FROM objects o
JOIN object_classes c ON c.id = o.class_id
JOIN chain ch ON ch.id = o.id
WHERE o.type = 'object'
  AND (sqlc.arg('class_key')::text = '' OR c.key = sqlc.arg('class_key')::text);
