-- Server-side sessions (`ARCHITECTURE.md` §13).
-- Schema and table names match `tower_sessions_sqlx_store::PostgresStore`
-- (defaults: schema "tower_sessions", table "session", MessagePack payload).
-- Superseded by 0004 (scs/pgxstore sessions); kept as part of the version
-- history so the sqlx-to-goose baseline stays intact.

-- +goose Up

CREATE SCHEMA IF NOT EXISTS tower_sessions;

CREATE TABLE tower_sessions.session (
    id          TEXT PRIMARY KEY NOT NULL,
    data        BYTEA NOT NULL,
    expiry_date TIMESTAMPTZ NOT NULL
);

CREATE INDEX session_expiry_idx ON tower_sessions.session (expiry_date);
