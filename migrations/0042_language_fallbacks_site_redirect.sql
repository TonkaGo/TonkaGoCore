-- +goose Up
ALTER TABLE languages
    ADD COLUMN fallbacks JSONB NOT NULL DEFAULT '[]'::jsonb
    CHECK (jsonb_typeof(fallbacks) = 'array');
ALTER TABLE languages ADD COLUMN is_mandatory BOOLEAN NOT NULL DEFAULT FALSE;
-- The single fallback column migrates into the ordered list.
UPDATE languages SET fallbacks = to_jsonb(ARRAY[fallback])
WHERE fallback IS NOT NULL AND fallback <> '';
ALTER TABLE languages DROP COLUMN fallback;

ALTER TABLE sites ADD COLUMN redirect_unknown_domains BOOLEAN NOT NULL DEFAULT FALSE;
