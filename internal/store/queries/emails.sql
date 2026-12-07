-- name: InsertEmailLog :one
INSERT INTO email_log (document_id, subject, recipients, status, error, sent_by)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListEmailLog :many
SELECT * FROM email_log ORDER BY sent_at DESC, id DESC LIMIT 100;

-- name: CountEmailLog :one
SELECT count(*) FROM email_log;
