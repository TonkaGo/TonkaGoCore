-- Field collections (ReferenceCMS-style): reusable named field sets that a
-- class field of type 'fieldcollection' can hold as multiple entries.
-- The embedded fields are validated with the same field registry as
-- class definitions.

-- +goose Up
CREATE TABLE field_collections (
    key        TEXT PRIMARY KEY,
    title      TEXT NOT NULL DEFAULT '',
    fields     JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS field_collections;
