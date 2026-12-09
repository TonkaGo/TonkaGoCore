-- name: ListLanguages :many
SELECT code, name, is_default, active, fallbacks, is_mandatory
FROM languages
ORDER BY is_default DESC, code;

-- name: GetDefaultLanguage :one
SELECT code FROM languages WHERE is_default = TRUE;

-- name: GetLanguage :one
SELECT code, name, is_default, active, fallbacks, is_mandatory
FROM languages WHERE code = $1;

-- name: InsertLanguage :one
INSERT INTO languages (code, name, is_default, active, fallbacks, is_mandatory)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING code, name, is_default, active, fallbacks, is_mandatory;

-- name: UpdateLanguage :one
UPDATE languages SET name = $2, is_default = $3, active = $4, fallbacks = $5, is_mandatory = $6
WHERE code = $1
RETURNING code, name, is_default, active, fallbacks, is_mandatory;

-- name: DeleteLanguage :execrows
DELETE FROM languages WHERE code = $1;

-- name: ClearDefaultLanguage :exec
UPDATE languages SET is_default = FALSE WHERE is_default = TRUE AND code <> $1;
