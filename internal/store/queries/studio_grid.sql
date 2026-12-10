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
