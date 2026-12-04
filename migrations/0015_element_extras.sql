-- Element extras (ReferenceCMS style): predefined properties, per-element
-- properties (with inheritance), tags and notes — shared across
-- documents, assets and objects (element_kind discriminates).

-- +goose Up

CREATE TABLE predefined_properties (
  id            BIGSERIAL PRIMARY KEY,
  name          TEXT NOT NULL,
  key           TEXT NOT NULL,
  type          TEXT NOT NULL,
  data          TEXT NOT NULL DEFAULT '',
  description   TEXT NOT NULL DEFAULT '',
  inheritable   BOOLEAN NOT NULL DEFAULT FALSE,
  element_types TEXT[] NOT NULL DEFAULT '{}',
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (key, type)
);

CREATE TABLE element_properties (
  element_kind TEXT NOT NULL,
  element_id   BIGINT NOT NULL,
  key          TEXT NOT NULL,
  type         TEXT NOT NULL,
  data         TEXT NOT NULL DEFAULT '',
  inheritable  BOOLEAN NOT NULL DEFAULT FALSE,
  PRIMARY KEY (element_kind, element_id, key)
);

CREATE TABLE tags (
  id         BIGSERIAL PRIMARY KEY,
  name       TEXT NOT NULL,
  parent_id  BIGINT REFERENCES tags(id) ON DELETE CASCADE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE element_tags (
  element_kind TEXT NOT NULL,
  element_id   BIGINT NOT NULL,
  tag_id       BIGINT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
  PRIMARY KEY (element_kind, element_id, tag_id)
);

CREATE TABLE element_notes (
  id           BIGSERIAL PRIMARY KEY,
  element_kind TEXT NOT NULL,
  element_id   BIGINT NOT NULL,
  type         TEXT NOT NULL DEFAULT 'note',
  title        TEXT NOT NULL DEFAULT '',
  description  TEXT NOT NULL DEFAULT '',
  user_id      BIGINT REFERENCES users(id) ON DELETE SET NULL,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_element_properties_element ON element_properties (element_kind, element_id);
CREATE INDEX idx_element_tags_element ON element_tags (element_kind, element_id);
CREATE INDEX idx_element_tags_tag ON element_tags (tag_id);
CREATE INDEX idx_element_notes_element ON element_notes (element_kind, element_id);

-- +goose Down

DROP TABLE IF EXISTS element_notes;
DROP TABLE IF EXISTS element_tags;
DROP TABLE IF EXISTS tags;
DROP TABLE IF EXISTS element_properties;
DROP TABLE IF EXISTS predefined_properties;
