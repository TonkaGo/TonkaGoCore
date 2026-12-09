-- Dependencies (editor-style): requires/required-by computed from the
-- existing relations mirror and the document link targets.

-- name: DependencyRequiresFromRelations :many
SELECT target_type, target_id, field_name FROM relations
WHERE source_type = $1 AND source_id = $2;

-- name: DependencyRequiredByViaRelations :many
SELECT source_type, source_id, field_name FROM relations
WHERE target_type = $1 AND target_id = $2;

-- name: DependencyDocumentLinks :many
SELECT id, path, link_document_id, link_asset_id FROM documents
WHERE link_document_id IS NOT NULL OR link_asset_id IS NOT NULL;

-- Editable references: image editables and gallery brick payloads
-- (live rows and working drafts) that point at one asset.

-- name: DependencyDocumentEditableAssetRefs :many
SELECT refs.ref FROM (
  SELECT e.data ->> 'asset_id' AS ref
  FROM document_editables e
  WHERE e.document_id = $1 AND e.type = 'image'
  UNION ALL
  SELECT jsonb_array_elements_text(e.data -> 'asset_ids')
  FROM document_editables e
  WHERE e.document_id = $1 AND e.data ? 'asset_ids'
  UNION ALL
  SELECT e.data ->> 'asset_id'
  FROM document_editables_draft e
  WHERE e.document_id = $1 AND e.type = 'image'
  UNION ALL
  SELECT (CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END) ->> 'asset_id'
  FROM document_editables e
  WHERE e.document_id = $1 AND e.type = 'core/pdf'
  UNION ALL
  SELECT (CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END) ->> 'asset_id'
  FROM document_editables_draft e
  WHERE e.document_id = $1 AND e.type = 'core/pdf'
  UNION ALL
  SELECT (CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END) ->> 'asset_id'
  FROM document_editables e
  WHERE e.document_id = $1 AND e.type = 'core/video'
  UNION ALL
  SELECT (CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END) ->> 'asset_id'
  FROM document_editables_draft e
  WHERE e.document_id = $1 AND e.type = 'core/video'
  UNION ALL
  SELECT jsonb_array_elements_text(e.data -> 'asset_ids')
  FROM document_editables_draft e
  WHERE e.document_id = $1 AND e.data ? 'asset_ids'
) refs WHERE refs.ref ~ '^[0-9]+$';

-- name: DependencyRequiredByEditables :many
SELECT DISTINCT d.id, d.path, e.name FROM documents d
JOIN document_editables e ON e.document_id = d.id
WHERE e.type = 'image' AND e.data ->> 'asset_id' = $1::text
   OR (e.data ? 'asset_ids' AND e.data -> 'asset_ids' ? $1::text)
   OR CASE WHEN e.type = 'core/pdf' THEN (CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END) ->> 'asset_id' = $1::text ELSE false END
   OR CASE WHEN e.type = 'core/video' THEN (CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END) ->> 'asset_id' = $1::text ELSE false END
UNION
SELECT DISTINCT d.id, d.path, e.name FROM documents d
JOIN document_editables_draft e ON e.document_id = d.id
WHERE e.type = 'image' AND e.data ->> 'asset_id' = $1::text
   OR (e.data ? 'asset_ids' AND e.data -> 'asset_ids' ? $1::text)
   OR CASE WHEN e.type = 'core/pdf' THEN (CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END) ->> 'asset_id' = $1::text ELSE false END
   OR CASE WHEN e.type = 'core/video' THEN (CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END) ->> 'asset_id' = $1::text ELSE false END;

-- Snippet document links are dependencies in both live and draft content.
-- name: DependencyEditableSnippetsRequires :many
WITH editables AS (
  SELECT e.name, CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END AS data
  FROM document_editables e WHERE e.document_id = sqlc.arg(source_document_id) AND e.type = 'core/snippet'
  UNION ALL
  SELECT e.name, CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END
  FROM document_editables_draft e WHERE e.document_id = sqlc.arg(source_document_id) AND e.type = 'core/snippet'
)
SELECT DISTINCT (e.data ->> 'document_id')::bigint AS target_id
FROM editables e
WHERE e.data ->> 'document_id' ~ '^[1-9][0-9]*$';

-- name: DependencyEditableSnippetsRequiredBy :many
WITH editables AS (
  SELECT e.document_id, e.name, CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END AS data
  FROM document_editables e WHERE e.type = 'core/snippet'
  UNION ALL
  SELECT e.document_id, e.name, CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END
  FROM document_editables_draft e WHERE e.type = 'core/snippet'
)
SELECT DISTINCT d.id, d.path, e.name
FROM editables e
JOIN documents d ON d.id = e.document_id
WHERE e.data ->> 'document_id' = sqlc.arg(target_id)::text;

-- name: DependencyBrickFolderRequires :many
WITH editables AS (
  SELECT e.name, CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END AS data
  FROM document_editables e WHERE e.document_id = sqlc.arg(source_document_id) AND e.name LIKE 'areas:%'
  UNION ALL
  SELECT e.name, CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END
  FROM document_editables_draft e WHERE e.document_id = sqlc.arg(source_document_id) AND e.name LIKE 'areas:%'
)
SELECT DISTINCT e.name, ltrim(ltrim(btrim(brick -> 'data' ->> definition.field), '+'), '0') AS asset_id
FROM editables e
CROSS JOIN LATERAL jsonb_array_elements(
  CASE WHEN jsonb_typeof(e.data -> 'bricks') = 'array'
    THEN e.data -> 'bricks' ELSE '[]'::jsonb END
) brick
JOIN jsonb_to_recordset(sqlc.arg(settings)::jsonb) AS definition(type text, field text)
  ON brick ->> 'type' = definition.type
WHERE btrim(brick -> 'data' ->> definition.field) ~ '^\+?[0-9]+$'
  AND ltrim(ltrim(btrim(brick -> 'data' ->> definition.field), '+'), '0') <> '';

-- name: DependencyBrickFolderRequiredBy :many
WITH editables AS (
  SELECT e.document_id, e.name, CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END AS data
  FROM document_editables e WHERE e.name LIKE 'areas:%'
  UNION ALL
  SELECT e.document_id, e.name, CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END
  FROM document_editables_draft e WHERE e.name LIKE 'areas:%'
)
SELECT DISTINCT d.id, d.path, e.name
FROM editables e
JOIN documents d ON d.id = e.document_id
CROSS JOIN LATERAL jsonb_array_elements(
  CASE WHEN jsonb_typeof(e.data -> 'bricks') = 'array'
    THEN e.data -> 'bricks' ELSE '[]'::jsonb END
) brick
JOIN jsonb_to_recordset(sqlc.arg(settings)::jsonb) AS definition(type text, field text)
  ON brick ->> 'type' = definition.type
WHERE btrim(brick -> 'data' ->> definition.field) ~ '^\+?[0-9]+$'
  AND ltrim(ltrim(btrim(brick -> 'data' ->> definition.field), '+'), '0') = sqlc.arg(asset_id)::text;

-- name: DependencyEditableRelationsRequires :many
WITH editables AS (
  SELECT e.name, e.type, CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END AS data
  FROM document_editables e WHERE e.document_id = sqlc.arg(source_document_id) AND e.type IN ('core/relation', 'core/relations')
  UNION ALL
  SELECT e.name, e.type, CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END
  FROM document_editables_draft e WHERE e.document_id = sqlc.arg(source_document_id) AND e.type IN ('core/relation', 'core/relations')
), refs AS (
  SELECT e.name, ref
  FROM editables e
  CROSS JOIN LATERAL jsonb_array_elements(
    CASE WHEN e.type = 'core/relation' AND jsonb_typeof(e.data -> 'value') = 'object'
      THEN jsonb_build_array(e.data -> 'value')
      WHEN e.type = 'core/relations' AND jsonb_typeof(e.data -> 'values') = 'array'
      THEN e.data -> 'values' ELSE '[]'::jsonb END
  ) ref
)
SELECT DISTINCT name, (ref ->> 'type')::text AS target_type, (ref ->> 'id')::text AS target_id
FROM refs WHERE ref ->> 'type' IN ('document', 'asset', 'object')
  AND ref ->> 'id' ~ '^[1-9][0-9]*$';

-- name: DependencyEditableRelationsRequiredBy :many
WITH editables AS (
  SELECT e.document_id, e.name, e.type, CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END AS data
  FROM document_editables e WHERE e.type IN ('core/relation', 'core/relations')
  UNION ALL
  SELECT e.document_id, e.name, e.type, CASE WHEN jsonb_typeof(e.data) = 'string' THEN (e.data #>> '{}')::jsonb ELSE e.data END
  FROM document_editables_draft e WHERE e.type IN ('core/relation', 'core/relations')
), refs AS (
  SELECT e.document_id, e.name, ref
  FROM editables e
  CROSS JOIN LATERAL jsonb_array_elements(
    CASE WHEN e.type = 'core/relation' AND jsonb_typeof(e.data -> 'value') = 'object'
      THEN jsonb_build_array(e.data -> 'value')
      WHEN e.type = 'core/relations' AND jsonb_typeof(e.data -> 'values') = 'array'
      THEN e.data -> 'values' ELSE '[]'::jsonb END
  ) ref
)
SELECT DISTINCT d.id, d.path, refs.name FROM refs
JOIN documents d ON d.id = refs.document_id
WHERE refs.ref ->> 'type' = sqlc.arg(target_type)::text
  AND refs.ref ->> 'id' = sqlc.arg(target_id)::text;
