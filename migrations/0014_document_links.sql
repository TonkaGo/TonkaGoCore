-- Link documents (ReferenceCMS-style): an internal link references a
-- document or asset by ID so the URL follows moves and renames; an
-- external link stores its target (URL or mailto:) in link_target.

-- +goose Up

ALTER TABLE documents ADD COLUMN link_document_id BIGINT REFERENCES documents(id) ON DELETE SET NULL;
ALTER TABLE documents ADD COLUMN link_asset_id     BIGINT REFERENCES assets(id)     ON DELETE SET NULL;

CREATE INDEX documents_link_document ON documents (link_document_id);
CREATE INDEX documents_link_asset    ON documents (link_asset_id);

-- +goose Down

DROP INDEX IF EXISTS documents_link_asset;
DROP INDEX IF EXISTS documents_link_document;
ALTER TABLE documents DROP COLUMN IF EXISTS link_asset_id;
ALTER TABLE documents DROP COLUMN IF EXISTS link_document_id;
