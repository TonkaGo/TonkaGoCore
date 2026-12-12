-- +goose Up
-- Select option list metadata (ReferenceCMS parity): an optional
-- grouping label and an administrators-only restriction. Lists
-- marked admin_only are only offered to administrators in the
-- studio editors; the API enforces it for reads of the list
-- contents used by editors.
ALTER TABLE select_options ADD COLUMN IF NOT EXISTS group_name text NOT NULL DEFAULT '';
ALTER TABLE select_options ADD COLUMN IF NOT EXISTS admin_only boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE select_options DROP COLUMN IF EXISTS admin_only;
ALTER TABLE select_options DROP COLUMN IF EXISTS group_name;
