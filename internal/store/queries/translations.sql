-- name: LinkDocumentTranslation :exec
UPDATE documents SET translation_group_id = $2, updated_at = now()
WHERE id = $1;

-- name: ListDocumentsByTranslationGroup :many
SELECT * FROM documents
WHERE translation_group_id = $1
ORDER BY language;

-- name: NextTranslationGroup :one
SELECT COALESCE(max(translation_group_id), 0) + 1 AS next FROM documents;
