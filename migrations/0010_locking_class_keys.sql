-- Locking for tree nodes, unique class keys and class groups.

-- +goose Up

ALTER TABLE objects ADD COLUMN locked BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE assets ADD COLUMN locked BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE object_classes ADD COLUMN key TEXT UNIQUE;
ALTER TABLE object_classes ADD COLUMN group_name TEXT NOT NULL DEFAULT '';
UPDATE object_classes SET key = LOWER(name) WHERE key IS NULL OR key = '';
ALTER TABLE object_classes ALTER COLUMN key SET NOT NULL;
