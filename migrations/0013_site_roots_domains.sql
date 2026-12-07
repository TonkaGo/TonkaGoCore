-- Sites become Referenz-CMS-like: a site has a root document (the
-- "Startseite"), any number of domains (host matching for multi-site
-- delivery) and an optional 404 error page.

-- +goose Up
ALTER TABLE sites
  ADD COLUMN root_document_id BIGINT REFERENCES documents(id) ON DELETE SET NULL,
  ADD COLUMN domains TEXT[] NOT NULL DEFAULT '{}',
  ADD COLUMN error_document_id BIGINT REFERENCES documents(id) ON DELETE SET NULL;
