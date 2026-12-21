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
WITH RECURSIVE scoped AS (
    SELECT o.id, o.parent_id
    FROM objects o JOIN object_classes c ON c.id = o.class_id
    WHERE o.type = 'object'
      AND (sqlc.arg('class_key')::text = '' OR c.key = sqlc.arg('class_key')::text)
      AND (NOT sqlc.arg('has_published')::boolean OR o.published = sqlc.arg('published')::boolean)
      AND (sqlc.arg('parent_path')::text = '' OR position(sqlc.arg('parent_path')::text || '/' IN o.path) = 1)
),
-- Only text search needs working versions. Include inheritance parents
-- outside the folder or publication filter before testing the text.
sources(id, parent_id) AS (
    SELECT id, parent_id FROM scoped WHERE sqlc.arg('query')::text <> ''
    UNION
    SELECT p.id, p.parent_id FROM sources s
    JOIN objects child ON child.id = s.id AND child.inherit_parent
    JOIN objects p ON p.id = s.parent_id
),
matched AS (
    SELECT o.id FROM sources s JOIN objects o ON o.id = s.id
    LEFT JOIN LATERAL (
        SELECT snapshot FROM versions
        WHERE element_type = 'object' AND element_id = o.id
        ORDER BY version_number DESC LIMIT 1
    ) v ON true
    WHERE o.key ILIKE '%' || sqlc.arg('query')::text || '%'
       OR o.path ILIKE '%' || sqlc.arg('query')::text || '%'
       OR COALESCE(v.snapshot, o.data)::text ILIKE '%' || sqlc.arg('query')::text || '%'
),
descendants(id) AS (
    SELECT id FROM matched
    UNION
    SELECT o.id FROM objects o JOIN descendants d ON o.parent_id = d.id
    WHERE o.inherit_parent
)
SELECT id FROM scoped
WHERE sqlc.arg('query')::text = '' OR id IN (SELECT id FROM descendants);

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

-- name: StudioMetadataPage :one
-- Only non-content sorts with no text search qualify. The caller passes
-- visible IDs after the shared workspace and inheritance checks for editors.
WITH eligible AS (
    SELECT o.id, o.key, o.path, c.key AS class_key, o.published, o.created_at, o.updated_at
    FROM objects o JOIN object_classes c ON c.id = o.class_id
    WHERE o.type = 'object'
      AND (sqlc.arg('is_admin')::boolean OR o.id = ANY(sqlc.arg('visible_ids')::bigint[]))
      AND (sqlc.arg('class_key')::text = '' OR c.key = sqlc.arg('class_key')::text)
      AND (NOT sqlc.arg('has_published')::boolean OR o.published = sqlc.arg('published')::boolean)
      AND (sqlc.arg('parent_path')::text = '' OR position(sqlc.arg('parent_path')::text || '/' IN o.path) = 1)
)
SELECT count(*)::bigint AS total,
    ARRAY(SELECT id FROM eligible ORDER BY
        CASE WHEN sqlc.arg('sort_by')::text = 'id desc' THEN id END DESC,
        CASE WHEN sqlc.arg('sort_by')::text = 'key asc' THEN key END ASC,
        CASE WHEN sqlc.arg('sort_by')::text = 'key desc' THEN key END DESC,
        CASE WHEN sqlc.arg('sort_by')::text = 'path asc' THEN path END ASC,
        CASE WHEN sqlc.arg('sort_by')::text = 'path desc' THEN path END DESC,
        CASE WHEN sqlc.arg('sort_by')::text = 'class_key asc' THEN class_key END ASC,
        CASE WHEN sqlc.arg('sort_by')::text = 'class_key desc' THEN class_key END DESC,
        CASE WHEN sqlc.arg('sort_by')::text = 'published asc' THEN published END ASC,
        CASE WHEN sqlc.arg('sort_by')::text = 'published desc' THEN published END DESC,
        CASE WHEN sqlc.arg('sort_by')::text = 'created_at asc' THEN created_at END ASC,
        CASE WHEN sqlc.arg('sort_by')::text = 'created_at desc' THEN created_at END DESC,
        CASE WHEN sqlc.arg('sort_by')::text = 'updated_at asc' THEN updated_at END ASC,
        CASE WHEN sqlc.arg('sort_by')::text = 'updated_at desc' THEN updated_at END DESC,
        id ASC
        LIMIT sqlc.arg('page_size')::int OFFSET sqlc.arg('page_offset')::bigint
    )::bigint[] AS page_ids
FROM eligible;
