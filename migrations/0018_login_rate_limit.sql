-- Login rate limiting (persistent per username + IP): the limiter
-- counts failed attempts and locks the username for a window.

-- +goose Up

CREATE TABLE login_attempts (
  key         TEXT PRIMARY KEY,           -- "username" or "ip:<addr>"
  failures    INTEGER NOT NULL DEFAULT 0,
  last_failure TIMESTAMPTZ NOT NULL DEFAULT now(),
  locked_until TIMESTAMPTZ
);

CREATE INDEX login_attempts_expiry ON login_attempts (last_failure);

-- +goose Down

DROP TABLE IF EXISTS login_attempts;
