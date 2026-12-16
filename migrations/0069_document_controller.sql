-- +goose Up
-- Document-level template controller selection: a page can pin a
-- registered controller key in its settings (empty = the template's
-- own registration applies).
ALTER TABLE documents ADD COLUMN controller text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE documents DROP COLUMN controller;
