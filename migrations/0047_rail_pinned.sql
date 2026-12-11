-- +goose Up
-- Per-user studio rail pinning: ordered list of admin/plugin keys the
-- user pinned to the left icon rail (see PluginRail). JSON array of
-- strings, empty by default; visibility still follows the user's
-- rights at render time.
ALTER TABLE users ADD COLUMN IF NOT EXISTS rail_pinned jsonb NOT NULL DEFAULT '[]'::jsonb;

-- +goose Down
ALTER TABLE users DROP COLUMN IF EXISTS rail_pinned;
