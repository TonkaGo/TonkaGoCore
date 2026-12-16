-- Content references (see migrations/0074_content_references.sql).

-- name: DeleteContentReferences :exec
DELETE FROM content_references WHERE document_id = $1 AND scope = $2;

-- name: ListContentReferenceSources :many
SELECT DISTINCT document_id, scope FROM content_references
WHERE target_type = sqlc.arg(target_type) AND target_id = sqlc.arg(target_id);

-- name: ListAllDocumentIDs :many
SELECT id FROM documents ORDER BY id;

-- name: InsertContentReference :exec
INSERT INTO content_references (document_id, scope, field_name, target_type, target_id)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT DO NOTHING;
