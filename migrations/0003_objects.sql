-- Datenobjekte: Klassen, Objektbaum, Beziehungen (`ARCHITECTURE.md` §5.5, §7).
-- Forward-only migration: never edit after it has been applied.

-- +goose Up

CREATE TABLE object_classes (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,                    -- 'Product', 'NewsArticle'
    definition JSONB NOT NULL,                          -- field definitions, see §7
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE objects (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    parent_id  BIGINT REFERENCES objects(id),
    key        TEXT NOT NULL,
    path       TEXT NOT NULL UNIQUE,                    -- '/news/my-article'
    type       TEXT NOT NULL CHECK (type IN ('folder', 'object')),
    class_id   BIGINT REFERENCES object_classes(id),
    published  BOOLEAN NOT NULL DEFAULT FALSE,
    data       JSONB NOT NULL DEFAULT '{}',             -- field values, localized fields nested
    sort_index INTEGER NOT NULL DEFAULT 0,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (parent_id, key)
);

CREATE INDEX objects_data_gin ON objects USING GIN (data jsonb_path_ops);
CREATE INDEX objects_class_id ON objects (class_id);
CREATE INDEX objects_parent ON objects (parent_id);
CREATE INDEX objects_updated ON objects (updated_at DESC);

-- Relations, so reverse lookups ("where is X used?") are fast (§5.5).
CREATE TABLE relations (
    source_type TEXT   NOT NULL,                        -- 'object', 'document'
    source_id   BIGINT NOT NULL,
    field_name  TEXT   NOT NULL,
    target_type TEXT   NOT NULL,                        -- 'object', 'asset', 'document'
    target_id   BIGINT NOT NULL,
    position    INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (source_type, source_id, field_name, target_type, target_id)
);

CREATE INDEX relations_target ON relations (target_type, target_id);
