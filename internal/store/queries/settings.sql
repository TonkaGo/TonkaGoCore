-- name: GetSetting :one
SELECT key, value, updated_at FROM settings WHERE key = $1;

-- name: ListSettings :many
SELECT key, value, updated_at FROM settings ORDER BY key;

-- name: UpsertSetting :exec
INSERT INTO settings (key, value, updated_at) VALUES ($1, $2, now())
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now();

-- name: ListTranslations :many
SELECT domain, key, language, text FROM translations
UNION ALL
SELECT 'studio' AS domain, key, language, text FROM studio_translations
ORDER BY domain, key, language;

-- name: ListTranslationsByLanguage :many
SELECT domain, key, language, text FROM translations WHERE translations.language = $1
UNION ALL
SELECT 'studio' AS domain, key, language, text FROM studio_translations WHERE studio_translations.language = $1
ORDER BY domain, key;

-- name: UpsertTranslation :exec
INSERT INTO translations (domain, key, language, text) VALUES ($1, $2, $3, $4)
ON CONFLICT (domain, key, language) DO UPDATE SET text = EXCLUDED.text;

-- name: DeleteTranslation :execrows
DELETE FROM translations WHERE domain = $1 AND key = $2;

-- name: InsertMissingTranslation :exec
INSERT INTO translations (domain, key, language, text) VALUES ($1, $2, $3, $4)
ON CONFLICT (domain, key, language) DO NOTHING;

-- name: EnsureStudioLanguage :exec
INSERT INTO studio_languages (code) VALUES ($1) ON CONFLICT DO NOTHING;

-- name: UpsertStudioTranslation :exec
INSERT INTO studio_translations (key, language, text) VALUES ($1, $2, $3)
ON CONFLICT (key, language) DO UPDATE SET text = EXCLUDED.text;

-- name: DeleteStudioTranslation :execrows
DELETE FROM studio_translations WHERE key = $1;

-- name: InsertMissingStudioTranslation :exec
INSERT INTO studio_translations (key, language, text) VALUES ($1, $2, $3)
ON CONFLICT (key, language) DO NOTHING;

-- name: InstallTranslation :exec
-- Adds a catalog text. An existing text is replaced when nobody edited it
-- since the last installation, or always with overwrite. A row that was only
-- recorded on the first request holds its key as text and counts as unedited.
INSERT INTO translations AS current (domain, key, language, text, delivered)
VALUES (sqlc.arg(domain), sqlc.arg(key), sqlc.arg(language), sqlc.arg(text), sqlc.arg(text))
ON CONFLICT (domain, key, language) DO UPDATE SET delivered = EXCLUDED.delivered,
    text = CASE WHEN sqlc.arg(overwrite)::boolean OR current.text = current.delivered
        OR (current.delivered IS NULL AND current.text = current.key) THEN EXCLUDED.text ELSE current.text END
WHERE current.delivered IS DISTINCT FROM EXCLUDED.delivered OR (sqlc.arg(overwrite)::boolean AND current.text <> EXCLUDED.text);

-- name: InstallStudioTranslation :exec
INSERT INTO studio_translations AS current (key, language, text, delivered)
VALUES (sqlc.arg(key), sqlc.arg(language), sqlc.arg(text), sqlc.arg(text))
ON CONFLICT (key, language) DO UPDATE SET delivered = EXCLUDED.delivered,
    text = CASE WHEN sqlc.arg(overwrite)::boolean OR current.text = current.delivered
        OR (current.delivered IS NULL AND current.text = current.key) THEN EXCLUDED.text ELSE current.text END
WHERE current.delivered IS DISTINCT FROM EXCLUDED.delivered OR (sqlc.arg(overwrite)::boolean AND current.text <> EXCLUDED.text);
