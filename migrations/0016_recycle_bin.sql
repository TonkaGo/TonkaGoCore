-- Recycle bin (ReferenceCMS style): deleted elements land here as JSON
-- snapshots (full row) so they can be restored to their original
-- path; purge removes them for good.

-- +goose Up

CREATE TABLE recycle_bin (
  id           BIGSERIAL PRIMARY KEY,
  element_kind TEXT NOT NULL,
  element_id   BIGINT NOT NULL,
  path         TEXT NOT NULL,
  key_name     TEXT NOT NULL,
  element_type TEXT NOT NULL DEFAULT '',
  payload      JSONB NOT NULL,
  deleted_by   BIGINT REFERENCES users(id) ON DELETE SET NULL,
  deleted_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX recycle_bin_kind ON recycle_bin (element_kind, deleted_at DESC);

-- +goose Down

DROP TABLE IF EXISTS recycle_bin;
