-- +goose Up
-- Drag & drop sorting for assets (like documents/objects): sibling
-- order is stored per parent and written by the reorder endpoint.
-- Folders stay grouped above files; sort_index orders within each
-- group.
ALTER TABLE assets ADD COLUMN IF NOT EXISTS sort_index integer NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE assets DROP COLUMN IF EXISTS sort_index;
