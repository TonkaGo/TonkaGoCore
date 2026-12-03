-- Server-side sessions for scs/pgxstore (`ARCHITECTURE_GO.md` §13).
-- Supersedes 0002 (tower_sessions); existing sessions become invalid and
-- users must log in again (docs/deployment.md).

-- +goose Up

CREATE TABLE sessions (
    token  TEXT PRIMARY KEY,
    data   BYTEA NOT NULL,
    expiry TIMESTAMPTZ NOT NULL
);

CREATE INDEX sessions_expiry_idx ON sessions (expiry);
