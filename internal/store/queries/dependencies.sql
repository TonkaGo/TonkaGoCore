-- Dependencies (ReferenceCMS style): requires/required-by computed from the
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
  SELECT jsonb_array_elements_text(e.data -> 'asset_ids')
  FROM document_editables_draft e
  WHERE e.document_id = $1 AND e.data ? 'asset_ids'
) refs WHERE refs.ref ~ '^[0-9]+$';

-- name: DependencyRequiredByEditables :many
SELECT DISTINCT d.id, d.path, e.name FROM documents d
JOIN document_editables e ON e.document_id = d.id
WHERE e.type = 'image' AND e.data ->> 'asset_id' = $1::text
   OR (e.data ? 'asset_ids' AND e.data -> 'asset_ids' ? $1::text)
UNION
SELECT DISTINCT d.id, d.path, e.name FROM documents d
JOIN document_editables_draft e ON e.document_id = d.id
WHERE e.type = 'image' AND e.data ->> 'asset_id' = $1::text
   OR (e.data ? 'asset_ids' AND e.data -> 'asset_ids' ? $1::text);
