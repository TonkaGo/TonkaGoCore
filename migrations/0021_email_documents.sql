-- Email documents (ReferenceCMS-style): a fifth document type that holds
-- subject/from/to in its settings plus editables as the mail body.

-- +goose Up

ALTER TABLE documents DROP CONSTRAINT IF EXISTS documents_type_check;
ALTER TABLE documents ADD CONSTRAINT documents_type_check
    CHECK (type IN ('page','snippet','link','folder','email'));

ALTER TABLE documents ADD COLUMN IF NOT EXISTS email_subject TEXT NOT NULL DEFAULT '';
ALTER TABLE documents ADD COLUMN IF NOT EXISTS email_from TEXT NOT NULL DEFAULT '';
ALTER TABLE documents ADD COLUMN IF NOT EXISTS email_to TEXT NOT NULL DEFAULT '';
ALTER TABLE documents ADD COLUMN IF NOT EXISTS email_reply_to TEXT NOT NULL DEFAULT '';
