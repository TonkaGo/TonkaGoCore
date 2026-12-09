-- +goose Up
CREATE TABLE document_editable_draft_states (
  document_id BIGINT PRIMARY KEY REFERENCES documents(id) ON DELETE CASCADE
);

INSERT INTO document_editable_draft_states (document_id)
SELECT DISTINCT document_id FROM document_editables_draft;
