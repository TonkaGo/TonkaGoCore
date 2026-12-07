-- Database hardening round (ReferenceCMS-model comparison):
-- 1. Drop the dead `tower_sessions.session` table — superseded by the
--    scs `sessions` table in 0004; nothing references it.
-- 2. og_image_asset_id gets the same FK/index treatment as the link
--    columns (0014): delete guard + force delete answer SET NULL.
-- 3. roles.allowed_classes (ReferenceCMS users.classes parity): a role can
--    restrict which object classes its users may create (union across
--    roles; empty = all classes).

-- +goose Up
DROP TABLE IF EXISTS tower_sessions.session;
DROP SCHEMA IF EXISTS tower_sessions;

ALTER TABLE documents ADD CONSTRAINT documents_og_image_fkey
    FOREIGN KEY (og_image_asset_id) REFERENCES assets(id) ON DELETE SET NULL;
CREATE INDEX documents_og_image ON documents (og_image_asset_id);

ALTER TABLE roles ADD COLUMN allowed_classes TEXT[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE roles DROP COLUMN IF EXISTS allowed_classes;
DROP INDEX IF EXISTS documents_og_image;
ALTER TABLE documents DROP CONSTRAINT IF EXISTS documents_og_image_fkey;
CREATE SCHEMA IF NOT EXISTS tower_sessions;
CREATE TABLE tower_sessions.session (
    id          TEXT PRIMARY KEY NOT NULL,
    data        BYTEA NOT NULL,
    expiry_date TIMESTAMPTZ NOT NULL
);
CREATE INDEX session_expiry_idx ON tower_sessions.session (expiry_date);
