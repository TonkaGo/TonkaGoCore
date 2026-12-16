-- Content references (see migrations/0074_content_references.sql).

-- name: DeleteContentReferences :exec
DELETE FROM content_references WHERE document_id = $1 AND scope = $2;

-- name: InsertContentReference :exec
INSERT INTO content_references (document_id, scope, field_name, target_type, target_id)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT DO NOTHING;
