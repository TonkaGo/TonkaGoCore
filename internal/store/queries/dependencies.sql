-- Dependencies (editor-style): requires/required-by computed from the
-- existing relations mirror and the document link targets.

-- name: DependencyRequiresFromRelations :many
SELECT target_type, target_id, field_name FROM relations
WHERE source_type = $1 AND source_id = $2;

-- name: DependencyRequiredByViaRelations :many
SELECT r.source_type, r.source_id, r.field_name FROM relations r
WHERE r.target_type = $1 AND r.target_id = $2
UNION
SELECT 'object'::text AS source_type, l.source_id, l.field_name FROM object_live_relations l
WHERE l.target_type = $1 AND l.target_id = $2;

-- name: DependencyDocumentLinks :many
SELECT id, path, link_document_id, link_asset_id FROM documents
WHERE link_document_id = sqlc.arg(document_id) OR link_asset_id = sqlc.arg(asset_id);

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
  SELECT jsonb_array_elements_text(e.data -> 'asset_ids')
  FROM document_editables_draft e
  WHERE e.document_id = $1 AND e.data ? 'asset_ids'
) refs WHERE refs.ref ~ '^[0-9]+$';

-- name: DependencyRequiredByEditables :many
SELECT DISTINCT d.id, d.path, e.name FROM documents d
JOIN document_editables e ON e.document_id = d.id
WHERE e.type = 'image' AND (e.data ->> 'asset_id' = $1::text
   OR (jsonb_typeof(e.data -> 'asset_ids') = 'array' AND EXISTS (SELECT 1 FROM jsonb_array_elements_text(e.data -> 'asset_ids') AS aid WHERE aid = $1::text)))
UNION
SELECT DISTINCT d.id, d.path, e.name FROM documents d
JOIN document_editables_draft e ON e.document_id = d.id
WHERE e.type = 'image' AND (e.data ->> 'asset_id' = $1::text
   OR (jsonb_typeof(e.data -> 'asset_ids') = 'array' AND EXISTS (SELECT 1 FROM jsonb_array_elements_text(e.data -> 'asset_ids') AS aid WHERE aid = $1::text)));

-- name: DependencyBrickFolderRequires :many
WITH editables AS (
  SELECT e.name, CASE WHEN jsonb_typeof(e.data) <> 'string' THEN e.data WHEN pg_input_is_valid(e.data #>> '{}', 'jsonb') THEN (e.data #>> '{}')::jsonb ELSE 'null'::jsonb END AS data
  FROM document_editables e WHERE e.document_id = sqlc.arg(source_document_id) AND e.name LIKE 'areas:%'
  UNION ALL
  SELECT e.name, CASE WHEN jsonb_typeof(e.data) <> 'string' THEN e.data WHEN pg_input_is_valid(e.data #>> '{}', 'jsonb') THEN (e.data #>> '{}')::jsonb ELSE 'null'::jsonb END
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

-- name: DependencyBrickAssetRequires :many
WITH editables AS (
  SELECT e.document_id, e.name, CASE WHEN jsonb_typeof(e.data) <> 'string' THEN e.data WHEN pg_input_is_valid(e.data #>> '{}', 'jsonb') THEN (e.data #>> '{}')::jsonb ELSE 'null'::jsonb END AS data
  FROM document_editables e WHERE e.document_id = sqlc.arg(source_document_id) AND e.name LIKE 'areas:%'
  UNION ALL
  SELECT e.document_id, e.name, CASE WHEN jsonb_typeof(e.data) <> 'string' THEN e.data WHEN pg_input_is_valid(e.data #>> '{}', 'jsonb') THEN (e.data #>> '{}')::jsonb ELSE 'null'::jsonb END
  FROM document_editables_draft e WHERE e.document_id = sqlc.arg(source_document_id) AND e.name LIKE 'areas:%'
)
SELECT DISTINCT e.name, ltrim(ltrim(btrim(ref.value), '+'), '0') AS asset_id
FROM editables e
CROSS JOIN LATERAL jsonb_array_elements(
  CASE WHEN jsonb_typeof(e.data -> 'bricks') = 'array' THEN e.data -> 'bricks' ELSE '[]'::jsonb END
) brick
JOIN jsonb_to_recordset(sqlc.arg(fields)::jsonb) AS definition(type text, field text, field_type text)
  ON brick ->> 'type' = definition.type
CROSS JOIN LATERAL (
  SELECT CASE WHEN jsonb_typeof(brick -> 'data' -> definition.field) = 'object'
    THEN brick -> 'data' -> definition.field ->> 'asset_id'
    ELSE brick -> 'data' ->> definition.field END AS value
  WHERE definition.field_type = 'asset'
  UNION ALL
  SELECT jsonb_array_elements_text(brick -> 'data' -> definition.field)
  WHERE definition.field_type = 'assetlist' AND jsonb_typeof(brick -> 'data' -> definition.field) = 'array'
  UNION ALL
  SELECT unnest(string_to_array(brick -> 'data' ->> definition.field, ','))
  WHERE definition.field_type = 'assetlist' AND jsonb_typeof(brick -> 'data' -> definition.field) = 'string'
) ref
WHERE btrim(ref.value) ~ '^\+?[0-9]+$'
  AND ltrim(ltrim(btrim(ref.value), '+'), '0') <> '';

-- name: DependencyBrickAssetRequiredBy :many
WITH editables AS (
  SELECT e.document_id, e.name, CASE WHEN jsonb_typeof(e.data) <> 'string' THEN e.data WHEN pg_input_is_valid(e.data #>> '{}', 'jsonb') THEN (e.data #>> '{}')::jsonb ELSE 'null'::jsonb END AS data
  FROM document_editables e WHERE e.name LIKE 'areas:%'
  UNION ALL
  SELECT e.document_id, e.name, CASE WHEN jsonb_typeof(e.data) <> 'string' THEN e.data WHEN pg_input_is_valid(e.data #>> '{}', 'jsonb') THEN (e.data #>> '{}')::jsonb ELSE 'null'::jsonb END
  FROM document_editables_draft e WHERE e.name LIKE 'areas:%'
)
SELECT DISTINCT d.id, d.path, e.name
FROM editables e JOIN documents d ON d.id = e.document_id
CROSS JOIN LATERAL jsonb_array_elements(
  CASE WHEN jsonb_typeof(e.data -> 'bricks') = 'array' THEN e.data -> 'bricks' ELSE '[]'::jsonb END
) brick
JOIN jsonb_to_recordset(sqlc.arg(fields)::jsonb) AS definition(type text, field text, field_type text)
  ON brick ->> 'type' = definition.type
CROSS JOIN LATERAL (
  SELECT CASE WHEN jsonb_typeof(brick -> 'data' -> definition.field) = 'object'
    THEN brick -> 'data' -> definition.field ->> 'asset_id'
    ELSE brick -> 'data' ->> definition.field END AS value
  WHERE definition.field_type = 'asset'
  UNION ALL
  SELECT jsonb_array_elements_text(brick -> 'data' -> definition.field)
  WHERE definition.field_type = 'assetlist' AND jsonb_typeof(brick -> 'data' -> definition.field) = 'array'
  UNION ALL
  SELECT unnest(string_to_array(brick -> 'data' ->> definition.field, ','))
  WHERE definition.field_type = 'assetlist' AND jsonb_typeof(brick -> 'data' -> definition.field) = 'string'
) ref
WHERE btrim(ref.value) ~ '^\+?[0-9]+$'
  AND ltrim(ltrim(btrim(ref.value), '+'), '0') = sqlc.arg(asset_id)::text;

-- name: DependencyBrickElementRequires :many
WITH editables AS (
  SELECT e.document_id, e.name, CASE WHEN jsonb_typeof(e.data) <> 'string' THEN e.data WHEN pg_input_is_valid(e.data #>> '{}', 'jsonb') THEN (e.data #>> '{}')::jsonb ELSE 'null'::jsonb END AS data
  FROM document_editables e WHERE e.document_id = sqlc.arg(source_document_id) AND e.name LIKE 'areas:%'
  UNION ALL
  SELECT e.document_id, e.name, CASE WHEN jsonb_typeof(e.data) <> 'string' THEN e.data WHEN pg_input_is_valid(e.data #>> '{}', 'jsonb') THEN (e.data #>> '{}')::jsonb ELSE 'null'::jsonb END
  FROM document_editables_draft e WHERE e.document_id = sqlc.arg(source_document_id) AND e.name LIKE 'areas:%'
)
SELECT DISTINCT e.name, COALESCE(brick -> 'data' -> definition.field ->> 'type', '')::text AS target_type,
       COALESCE(brick -> 'data' -> definition.field ->> 'id', '')::text AS target_id
FROM editables e
CROSS JOIN LATERAL jsonb_array_elements(
  CASE WHEN jsonb_typeof(e.data -> 'bricks') = 'array' THEN e.data -> 'bricks' ELSE '[]'::jsonb END
) brick
JOIN jsonb_to_recordset(sqlc.arg(settings)::jsonb) AS definition(type text, field text)
  ON brick ->> 'type' = definition.type
WHERE brick -> 'data' -> definition.field ->> 'type' IN ('asset', 'document', 'object')
  AND brick -> 'data' -> definition.field ->> 'id' ~ '^[1-9][0-9]*$';

-- name: DependencyBrickElementRequiredBy :many
WITH editables AS (
  SELECT e.document_id, e.name, CASE WHEN jsonb_typeof(e.data) <> 'string' THEN e.data WHEN pg_input_is_valid(e.data #>> '{}', 'jsonb') THEN (e.data #>> '{}')::jsonb ELSE 'null'::jsonb END AS data
  FROM document_editables e WHERE e.name LIKE 'areas:%'
  UNION ALL
  SELECT e.document_id, e.name, CASE WHEN jsonb_typeof(e.data) <> 'string' THEN e.data WHEN pg_input_is_valid(e.data #>> '{}', 'jsonb') THEN (e.data #>> '{}')::jsonb ELSE 'null'::jsonb END
  FROM document_editables_draft e WHERE e.name LIKE 'areas:%'
)
SELECT DISTINCT d.id, d.path, e.name
FROM editables e JOIN documents d ON d.id = e.document_id
CROSS JOIN LATERAL jsonb_array_elements(
  CASE WHEN jsonb_typeof(e.data -> 'bricks') = 'array' THEN e.data -> 'bricks' ELSE '[]'::jsonb END
) brick
JOIN jsonb_to_recordset(sqlc.arg(settings)::jsonb) AS definition(type text, field text)
  ON brick ->> 'type' = definition.type
WHERE brick -> 'data' -> definition.field ->> 'type' = sqlc.arg(target_type)::text
  AND brick -> 'data' -> definition.field ->> 'id' = sqlc.arg(target_id)::text;

-- name: DependencyBrickFolderRequiredBy :many
WITH editables AS (
  SELECT e.document_id, e.name, CASE WHEN jsonb_typeof(e.data) <> 'string' THEN e.data WHEN pg_input_is_valid(e.data #>> '{}', 'jsonb') THEN (e.data #>> '{}')::jsonb ELSE 'null'::jsonb END AS data
  FROM document_editables e WHERE e.name LIKE 'areas:%'
  UNION ALL
  SELECT e.document_id, e.name, CASE WHEN jsonb_typeof(e.data) <> 'string' THEN e.data WHEN pg_input_is_valid(e.data #>> '{}', 'jsonb') THEN (e.data #>> '{}')::jsonb ELSE 'null'::jsonb END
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

-- name: GridReferenceTargets :many
WITH editables AS (
 SELECT CASE WHEN jsonb_typeof(data)='string' AND pg_input_is_valid(data #>> '{}','jsonb')
 THEN (data #>> '{}')::jsonb ELSE data END AS data FROM (
 SELECT data FROM document_editables WHERE sqlc.arg(kind)::text='asset' OR name LIKE 'areas:%'
 UNION ALL SELECT data FROM document_editables_draft WHERE sqlc.arg(kind)::text='asset' OR name LIKE 'areas:%'
 ) src
), bricks AS (
 SELECT brick FROM editables e CROSS JOIN LATERAL jsonb_array_elements(
 CASE WHEN jsonb_typeof(e.data->'bricks')='array' THEN e.data->'bricks' ELSE '[]'::jsonb END) brick
), targets(kind,ref) AS (
 SELECT target_type, target_id::text FROM relations
 UNION ALL SELECT target_type, target_id::text FROM object_live_relations
 UNION ALL SELECT 'asset', link_asset_id::text FROM documents WHERE link_asset_id IS NOT NULL
 UNION ALL SELECT 'asset', data->>'asset_id' FROM editables
 UNION ALL SELECT 'asset', jsonb_array_elements_text(CASE WHEN jsonb_typeof(data->'asset_ids')='array' THEN data->'asset_ids' ELSE '[]'::jsonb END) FROM editables
 UNION ALL SELECT 'asset', brick->'data'->>definition.field FROM bricks
 JOIN jsonb_to_recordset(sqlc.arg(folders)::jsonb) AS definition(type text,field text) ON brick->>'type'=definition.type
 UNION ALL SELECT brick->'data'->definition.field->>'type', brick->'data'->definition.field->>'id' FROM bricks
 JOIN jsonb_to_recordset(sqlc.arg(elements)::jsonb) AS definition(type text,field text) ON brick->>'type'=definition.type
 UNION ALL SELECT 'asset', ref.value FROM bricks
JOIN jsonb_to_recordset(sqlc.arg(fields)::jsonb) AS definition(type text, field text, field_type text)
  ON brick ->> 'type' = definition.type
CROSS JOIN LATERAL (
  SELECT CASE WHEN jsonb_typeof(brick -> 'data' -> definition.field) = 'object'
    THEN brick -> 'data' -> definition.field ->> 'asset_id'
    ELSE brick -> 'data' ->> definition.field END AS value
  WHERE definition.field_type = 'asset'
  UNION ALL
  SELECT jsonb_array_elements_text(brick -> 'data' -> definition.field)
  WHERE definition.field_type = 'assetlist' AND jsonb_typeof(brick -> 'data' -> definition.field) = 'array'
  UNION ALL
  SELECT unnest(string_to_array(brick -> 'data' ->> definition.field, ','))
  WHERE definition.field_type = 'assetlist' AND jsonb_typeof(brick -> 'data' -> definition.field) = 'string'
) ref
)
SELECT DISTINCT ltrim(btrim(ref), '+0')::text AS target FROM targets
WHERE kind=sqlc.arg(kind)::text AND btrim(ref) ~ '^\+?[0-9]+$';
