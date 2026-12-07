-- +goose Up
CREATE TABLE form_rate_limits (
    key TEXT PRIMARY KEY,
    attempts INTEGER NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX form_rate_limits_expiry ON form_rate_limits (expires_at);
