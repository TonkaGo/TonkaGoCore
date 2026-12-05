-- name: InsertDocument :one
INSERT INTO documents (site_id, parent_id, key, path, type, template, language, translation_group_id, sort_index, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: GetDocumentByID :one
SELECT * FROM documents WHERE id = $1;

-- name: GetDocumentByPath :one
SELECT * FROM documents WHERE path = $1;

-- name: ListDocumentChildren :many
SELECT * FROM documents WHERE parent_id = $1
ORDER BY sort_index, key;

-- name: ListRootDocuments :many
SELECT * FROM documents WHERE parent_id IS NULL
ORDER BY sort_index, key;

-- name: CountDocumentChildCounts :many
SELECT d.parent_id, count(*) AS count FROM documents d
WHERE d.parent_id IN (SELECT s.id FROM documents s WHERE s.parent_id = $1)
GROUP BY d.parent_id;

-- name: CountRootChildCounts :many
SELECT d.parent_id, count(*) AS count FROM documents d
WHERE d.parent_id IN (SELECT s.id FROM documents s WHERE s.parent_id IS NULL)
GROUP BY d.parent_id;

-- name: CountDocumentChildren :one
SELECT count(*) FROM documents WHERE parent_id = $1;

-- name: UpdateDocumentSettings :one
UPDATE documents SET template = $2, language = $3, seo_title = $4, seo_description = $5,
       seo_canonical = $6, seo_robots = $7, nav_name = $8, nav_title = $9, nav_hidden = $10,
       link_target = $11, link_document_id = $12, link_asset_id = $13,
       translation_group_id = $14,
       email_subject = $15, email_from = $16, email_to = $17, email_reply_to = $18,
       updated_at = now()
WHERE id = $1
RETURNING *;

-- name: RenameDocument :one
UPDATE documents SET key = $2, path = $3, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: SetDocumentLocked :one
UPDATE documents SET locked = $2, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteDocument :execrows
DELETE FROM documents WHERE id = $1;

-- name: UpsertDocumentEditableLive :exec
INSERT INTO document_editables (document_id, name, type, data) VALUES ($1, $2, $3, $4)
ON CONFLICT (document_id, name) DO UPDATE SET type = EXCLUDED.type, data = EXCLUDED.data;

-- name: ReplaceDocumentEditablesLive :exec
DELETE FROM document_editables WHERE document_id = $1;

-- name: ListDocumentEditablesLive :many
SELECT document_id, name, type, data FROM document_editables WHERE document_id = $1 ORDER BY name;

-- name: ListSites :many
SELECT * FROM sites ORDER BY id;

-- name: GetSiteByID :one
SELECT * FROM sites WHERE id = $1;

-- name: UpdateSite :one
UPDATE sites SET
  root_document_id = sqlc.arg('root_document_id'),
  domains = sqlc.arg('domains'),
  error_document_id = sqlc.arg('error_document_id'),
  redirect_to_main_domain = sqlc.arg('redirect_to_main_domain'),
  error_documents = sqlc.arg('error_documents'),
  name = COALESCE(sqlc.arg('name'), name),
  default_language = COALESCE(sqlc.arg('default_language'), default_language)
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: FindSiteByDomain :one
SELECT * FROM sites WHERE sqlc.arg('host')::text = ANY(domains) LIMIT 1;

-- name: ReplaceDocumentEditablesDraft :exec
DELETE FROM document_editables_draft WHERE document_id = $1;

-- name: UpsertDocumentEditableDraft :exec
INSERT INTO document_editables_draft (document_id, name, type, data, updated_at)
VALUES ($1, $2, $3, $4, now())
ON CONFLICT (document_id, name) DO UPDATE SET type = EXCLUDED.type, data = EXCLUDED.data, updated_at = now();

-- name: ListDocumentEditablesDraft :many
SELECT document_id, name, type, data, updated_at FROM document_editables_draft
WHERE document_id = $1 ORDER BY name;

-- name: ClearDocumentEditablesDraft :exec
DELETE FROM document_editables_draft WHERE document_id = $1;

-- name: SetDocumentPublished :one
UPDATE documents SET published = $2, updated_at = now() WHERE id = $1
RETURNING *;

-- name: UpdateDocumentType :one
UPDATE documents SET type = $2, updated_at = now() WHERE id = $1
RETURNING *;

-- name: ReorderDocument :execrows
UPDATE documents SET sort_index = $2, updated_at = now()
WHERE id = $1 AND parent_id IS NOT DISTINCT FROM sqlc.narg('parent_id');
