-- name: InsertDocument :one
INSERT INTO documents (site_id, parent_id, key, path, type, template, language, translation_group_id, sort_index, created_by, seo_title, nav_name, controller)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING *;

-- name: RestoreDocument :one
INSERT INTO documents (id, site_id, parent_id, key, path, type, template, language, translation_group_id, sort_index, created_by, seo_title, nav_name, controller)
OVERRIDING SYSTEM VALUE
SELECT rb.element_id, $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
FROM recycle_bin rb
WHERE rb.id = sqlc.arg(bin_id)::bigint AND rb.element_kind = 'document'
 AND rb.path = $4 AND rb.element_type = $5
 AND NOT EXISTS (SELECT 1 FROM recycle_bin other WHERE other.element_kind = rb.element_kind
                 AND other.element_id = rb.element_id AND other.id <> rb.id)
RETURNING *;

-- name: GetDocumentByID :one
SELECT * FROM documents WHERE id = $1;

-- name: GetDocumentByPath :one
SELECT * FROM documents WHERE path = $1;

-- name: ListDocumentChildren :many
SELECT sqlc.embed(node),
       (SELECT count(*) FROM documents child WHERE child.parent_id = node.id) AS child_count
FROM documents node WHERE node.parent_id = $1
ORDER BY sort_index, key;

-- name: ListDocumentChildIDsByTag :many
SELECT node.id FROM documents node
JOIN element_tags et ON et.element_kind = 'document' AND et.element_id = node.id
WHERE node.parent_id = sqlc.arg(parent_id)::bigint AND et.tag_id = sqlc.arg(tag_id)::bigint;

-- name: ListRootDocuments :many
SELECT sqlc.embed(node),
       (SELECT count(*) FROM documents child WHERE child.parent_id = node.id) AS child_count
FROM documents node WHERE node.parent_id IS NULL
ORDER BY sort_index, key;

-- name: CountDocumentChildren :one
SELECT count(*) FROM documents WHERE parent_id = $1;

-- name: SearchDocumentGrid :many
SELECT * FROM documents
WHERE ($1 = '' OR key ILIKE $1 OR path ILIKE $1 OR nav_name ILIKE $1)
  AND ($2 = '' OR type = $2)
ORDER BY path ASC
LIMIT $3 OFFSET $4;

-- name: CountDocumentGrid :one
SELECT count(*) FROM documents
WHERE ($1 = '' OR key ILIKE $1 OR path ILIKE $1 OR nav_name ILIKE $1)
  AND ($2 = '' OR type = $2);

-- name: UpdateDocumentSettings :one
UPDATE documents SET template = $2, language = $3, seo_title = $4, seo_description = $5,
       seo_canonical = $6, seo_robots = $7, nav_name = $8, nav_title = $9, nav_hidden = $10,
       link_target = $11, link_document_id = $12, link_asset_id = $13,
       translation_group_id = $14,
       email_subject = $15, email_from = $16, email_to = $17, email_reply_to = $18,
       controller = $19,
       static_enabled = $20, static_lifetime_minutes = $21,
       email_cc = $22, email_bcc = $23,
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

-- name: DeleteDocumentsByIDs :execrows
DELETE FROM documents WHERE id = ANY(sqlc.arg('ids')::bigint[]);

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
  is_default = sqlc.arg('is_default'),
  redirect_unknown_domains = sqlc.arg('redirect_unknown_domains'),
  mail_from = sqlc.arg('mail_from'), mail_profile = sqlc.arg('mail_profile'),
  revision = revision + 1,
  name = COALESCE(sqlc.arg('name'), name),
  default_language = COALESCE(sqlc.arg('default_language'), default_language)
WHERE id = sqlc.arg('id') AND revision = sqlc.arg('revision')
RETURNING *;

-- name: FindSiteByDomain :one
SELECT sites.* FROM sites JOIN site_domains ON site_domains.site_id = sites.id
WHERE site_domains.domain = lower(sqlc.arg('host')::text);

-- name: LockSiteSettings :exec
SELECT pg_advisory_xact_lock(190305601);

-- name: ClearDefaultSite :exec
UPDATE sites SET is_default = FALSE, revision = revision + 1
WHERE is_default AND id <> sqlc.arg('id');

-- name: InsertSite :one
INSERT INTO sites (key, name, default_language, root_document_id, domains,
  error_document_id, redirect_to_main_domain, error_documents, is_default,
  redirect_unknown_domains, mail_from, mail_profile)
VALUES (sqlc.arg('key'), sqlc.arg('name'), sqlc.arg('default_language'),
  sqlc.arg('root_document_id'), sqlc.arg('domains'), sqlc.arg('error_document_id'),
  sqlc.arg('redirect_to_main_domain'), sqlc.arg('error_documents'), sqlc.arg('is_default'),
  sqlc.arg('redirect_unknown_domains'), sqlc.arg('mail_from'), sqlc.arg('mail_profile'))
RETURNING *;

-- name: DeleteSiteDomains :exec
DELETE FROM site_domains WHERE site_id = $1;

-- name: InsertSiteDomain :exec
INSERT INTO site_domains (site_id, domain) VALUES ($1, $2);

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

-- name: MarkStaticGenerated :one
UPDATE documents SET static_generated_at = $2 WHERE id = $1
RETURNING *;

-- name: ClearStaticGenerated :one
UPDATE documents SET static_generated_at = NULL WHERE id = $1
RETURNING *;

-- name: ScanBundleDocuments :many
-- Path is unique. Resume at the last candidate even if access denied every row.
SELECT id, site_id, parent_id, key, path, type, template, language, published,
       seo_title, seo_description, nav_name, link_target, translation_group_id, updated_at
FROM documents
WHERE path > sqlc.arg(after_path)::text
  AND (sqlc.arg(term)::text = '' OR key ILIKE sqlc.arg(term) OR path ILIKE sqlc.arg(term) OR nav_name ILIKE sqlc.arg(term))
  AND (sqlc.arg(kind)::text = '' OR type = sqlc.arg(kind))
  AND NOT (type = ANY(sqlc.arg(excluded)::text[]))
  AND (sqlc.arg(lang)::text = '' OR language = sqlc.arg(lang))
  AND (sqlc.narg(live)::boolean IS NULL OR published = sqlc.narg(live))
  AND starts_with(path, sqlc.arg(prefix)::text)
ORDER BY path
LIMIT sqlc.arg(batch_size)::int;

-- name: ListDocumentSitePaths :many
SELECT s.id, s.key, coalesce(d.path, '')::text AS root_path
FROM sites s LEFT JOIN documents d ON d.id = s.root_document_id
ORDER BY s.id;

-- name: EditableDocumentPaths :many
SELECT id, path FROM documents WHERE id = ANY(sqlc.arg(ids)::bigint[]);

-- name: WorkingEditableBatch :many
-- Reject documents moved between permission evaluation and content retrieval.
-- A draft replaces the entire live set, even for fields absent from the draft.
WITH requested AS (
  SELECT unnest(sqlc.arg(ids)::bigint[]) AS id, unnest(sqlc.arg(paths)::text[]) AS path
), permitted AS (
  SELECT d.id FROM documents d JOIN requested r ON d.id = r.id AND d.path = r.path
), drafts AS (
  SELECT e.document_id, e.name, e.type, e.data
  FROM permitted p JOIN document_editables_draft e ON e.document_id = p.id
)
SELECT document_id, name, type, data FROM drafts
UNION ALL
SELECT e.document_id, e.name, e.type, e.data
FROM permitted p JOIN document_editables e ON e.document_id = p.id
WHERE NOT EXISTS (SELECT 1 FROM drafts WHERE drafts.document_id = p.id)
ORDER BY document_id, name;

-- name: LockDocumentsForRecycle :many
SELECT * FROM documents WHERE id = ANY(sqlc.arg(ids)::bigint[]) ORDER BY id FOR UPDATE;

-- name: FreeDocumentPathNumber :one
-- The lowest free number of a path: 1 is the path itself, 2 is "path-2" and
-- so on (see FreeObjectKeyNumber). Subpages end in more than a number.
WITH taken AS (
    SELECT CASE
        WHEN path = CAST(sqlc.arg('path') AS text) THEN 1
        WHEN substr(path, length(CAST(sqlc.arg('path') AS text)) + 2) ~ '^([2-9]|[1-9][0-9]{1,17})$'
            THEN CAST(substr(path, length(CAST(sqlc.arg('path') AS text)) + 2) AS bigint)
    END AS number
    FROM documents
    WHERE path = CAST(sqlc.arg('path') AS text) OR starts_with(path, CAST(sqlc.arg('path') AS text) || '-')
)
SELECT CAST(min(previous.number + 1) AS bigint) AS number
FROM (SELECT 0 AS number UNION ALL SELECT taken.number FROM taken) AS previous
WHERE NOT EXISTS (SELECT 1 FROM taken WHERE taken.number = previous.number + 1);
