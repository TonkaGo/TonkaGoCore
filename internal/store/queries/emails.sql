-- name: InsertEmailLog :one
INSERT INTO email_log (document_id, subject, recipients, status, error, sent_by, actor_kind,
  sender, reply_to, cc, bcc, params, attachments, html)
VALUES (sqlc.narg('document_id'), sqlc.arg('subject'), sqlc.arg('recipients'), sqlc.arg('status'),
  sqlc.narg('error'), sqlc.narg('sent_by'), sqlc.narg('actor_kind'), sqlc.arg('sender'),
  sqlc.arg('reply_to'), sqlc.arg('cc'), sqlc.arg('bcc'), sqlc.arg('params'),
  sqlc.arg('attachments'), sqlc.arg('html'))
RETURNING id, sent_at;

-- name: ListEmailLog :many
SELECT id, document_id, subject, recipients, status, error, sent_by, sent_at, actor_kind,
  sender, reply_to, cc, bcc, (html <> '')::boolean AS has_content
FROM email_log
WHERE (sqlc.arg('before')::bigint = 0 OR id < sqlc.arg('before')::bigint)
  AND (sqlc.arg('search')::text = '' OR subject ILIKE sqlc.arg('search')::text
    OR sender ILIKE sqlc.arg('search')::text
    OR array_to_string(recipients || cc || bcc, ' ') ILIKE sqlc.arg('search')::text)
ORDER BY id DESC LIMIT sqlc.arg('row_limit');

-- name: GetEmailLog :one
SELECT * FROM email_log WHERE id = $1;

-- name: CountEmailLog :one
SELECT count(*) FROM email_log
WHERE (sqlc.arg('search')::text = '' OR subject ILIKE sqlc.arg('search')::text
    OR sender ILIKE sqlc.arg('search')::text
    OR array_to_string(recipients || cc || bcc, ' ') ILIKE sqlc.arg('search')::text);

-- name: DeleteOldEmailLog :execrows
-- Keeps the newest mails and every mail that is not older than older_than.
DELETE FROM email_log
WHERE id <= (SELECT id FROM email_log ORDER BY id DESC OFFSET sqlc.arg('keep')::bigint LIMIT 1)
  AND sent_at < sqlc.arg('older_than')::timestamptz;
