-- Site refinement (ReferenceCMS-style): redirect secondary domains to the
-- main domain (first entry of domains) and per-language error pages
-- (404 selection via Accept-Language).

-- +goose Up
ALTER TABLE sites ADD COLUMN redirect_to_main_domain BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE sites ADD COLUMN error_documents JSONB NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE sites DROP COLUMN error_documents;
ALTER TABLE sites DROP COLUMN redirect_to_main_domain;
