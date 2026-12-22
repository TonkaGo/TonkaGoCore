-- name: ListTranslationDocuments :many
-- content_hash is the published content, or the newest saved one of a page
-- that is not online.
SELECT d.id, d.site_id, d.translation_group_id, d.path, d.type, coalesce(d.language, '')::text AS language, d.published,
       coalesce(v.content_hash, '')::text AS content_hash,
       coalesce(v.created_at, d.created_at)::timestamptz AS changed_at,
       coalesce(c.source_id, 0)::bigint AS checked_source_id, coalesce(c.source_hash, '')::text AS checked_hash,
       c.checked_at, coalesce(u.username, '')::text AS checked_by
FROM documents d
LEFT JOIN LATERAL (
    SELECT content_hash, created_at FROM versions
    WHERE element_type = 'document' AND element_id = d.id AND kind IN ('save', 'publish')
    ORDER BY (kind = 'publish' AND d.published) DESC, version_number DESC LIMIT 1
) v ON true
LEFT JOIN translation_checks c ON c.document_id = d.id
LEFT JOIN users u ON u.id = c.checked_by
WHERE d.type IN ('document', 'snippet')
ORDER BY d.path, d.id;

-- name: ConfirmTranslation :exec
INSERT INTO translation_checks (document_id, source_id, source_hash, checked_by)
VALUES (sqlc.arg(document_id), sqlc.arg(source_id), sqlc.arg(source_hash), sqlc.arg(checked_by))
ON CONFLICT (document_id) DO UPDATE SET source_id = EXCLUDED.source_id, source_hash = EXCLUDED.source_hash,
    checked_by = EXCLUDED.checked_by, checked_at = now();
