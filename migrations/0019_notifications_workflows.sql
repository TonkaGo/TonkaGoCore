-- Notifications (ReferenceCMS style): a per-user inbox for system events,
-- workflow assignments and finished jobs.

-- +goose Up

CREATE TABLE notifications (
  id        BIGSERIAL PRIMARY KEY,
  user_id   BIGINT REFERENCES users(id) ON DELETE CASCADE,
  title     TEXT NOT NULL,
  body      TEXT NOT NULL DEFAULT '',
  kind      TEXT NOT NULL DEFAULT 'system',
  read_at   TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX notifications_user ON notifications (user_id, created_at DESC);

-- Workflows (minimal ReferenceCMS-style places/transitions): definitions
-- live in the project config (YAML is parsed to this table shape at
-- load); elements get a workflow state row.
CREATE TABLE element_workflow_states (
  element_kind TEXT NOT NULL,
  element_id   BIGINT NOT NULL,
  workflow     TEXT NOT NULL,
  place        TEXT NOT NULL,
  updated_by   BIGINT REFERENCES users(id) ON DELETE SET NULL,
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (element_kind, element_id, workflow)
);

-- +goose Down

DROP TABLE IF EXISTS element_workflow_states;
DROP TABLE IF EXISTS notifications;
