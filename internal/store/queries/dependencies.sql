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
