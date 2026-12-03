-- Assets with folder tree, checksum storage keys and metadata
-- (ARCHITECTURE.md §5.4).

-- +goose Up

CREATE TABLE assets (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  parent_id   BIGINT REFERENCES assets(id),
  filename    TEXT NOT NULL,
  path        TEXT NOT NULL UNIQUE,
  type        TEXT NOT NULL CHECK (type IN ('folder','image','document','video','audio','other')),
  mime_type   TEXT,
  size_bytes  BIGINT,
  checksum    TEXT,
  storage_key TEXT,
  width       INTEGER,
  height      INTEGER,
  metadata    JSONB NOT NULL DEFAULT '{}',
  created_by  BIGINT REFERENCES users(id),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (parent_id, filename)
);

CREATE INDEX assets_path_prefix ON assets (path text_pattern_ops);
CREATE INDEX assets_parent ON assets (parent_id);

CREATE TABLE asset_versions (
  id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  asset_id     BIGINT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
  version      INTEGER NOT NULL,
  kind         TEXT NOT NULL CHECK (kind IN ('upload','edit','metadata')),
  user_id      BIGINT REFERENCES users(id) ON DELETE SET NULL,
  storage_key  TEXT NOT NULL,
  checksum     TEXT NOT NULL,
  size_bytes   BIGINT,
  width        INTEGER,
  height       INTEGER,
  metadata     JSONB NOT NULL DEFAULT '{}',
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (asset_id, version)
);

CREATE INDEX asset_versions_asset ON asset_versions (asset_id, version DESC);
