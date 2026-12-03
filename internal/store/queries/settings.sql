-- name: GetSetting :one
SELECT key, value, updated_at FROM settings WHERE key = $1;

-- name: ListSettings :many
SELECT key, value, updated_at FROM settings ORDER BY key;

-- name: UpsertSetting :exec
INSERT INTO settings (key, value, updated_at) VALUES ($1, $2, now())
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now();

-- name: ListTranslations :many
SELECT key, language, text FROM translations ORDER BY key, language;

-- name: ListTranslationsByLanguage :many
SELECT key, language, text FROM translations WHERE language = $1 ORDER BY key;

-- name: UpsertTranslation :exec
INSERT INTO translations (key, language, text) VALUES ($1, $2, $3)
ON CONFLICT (key, language) DO UPDATE SET text = EXCLUDED.text;

-- name: DeleteTranslation :execrows
DELETE FROM translations WHERE key = $1;
