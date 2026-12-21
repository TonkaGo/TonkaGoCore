-- name: LinkDocumentTranslation :exec
UPDATE documents SET translation_group_id = $2, updated_at = now()
WHERE id = $1;

-- name: ListDocumentsByTranslationGroup :many
SELECT * FROM documents
WHERE translation_group_id = $1
ORDER BY language;

-- name: NextTranslationGroup :one
-- Reserve groups while all language variants are in the recycle bin.
SELECT (coalesce(max(group_id), 0) + 1)::bigint AS next FROM (
 SELECT translation_group_id AS group_id FROM documents
 UNION ALL
 SELECT (payload->>'TranslationGroupID')::bigint FROM recycle_bin
 WHERE element_kind = 'document' AND payload->>'TranslationGroupID' IS NOT NULL
) AS reserved_groups;
