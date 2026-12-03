-- Unified version history for documents, assets and objects
-- (`ARCHITECTURE_GO.md` §5.7). Phase 2 fills it for objects first.

-- +goose Up

CREATE TABLE versions (
  id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  element_type   TEXT    NOT NULL CHECK (element_type IN ('document','object','asset')),
  element_id     BIGINT  NOT NULL,
  version_number INTEGER NOT NULL,                    -- fortlaufend pro Element
  kind           TEXT    NOT NULL CHECK (kind IN ('save','publish','unpublish')),
  user_id        BIGINT  REFERENCES users(id) ON DELETE SET NULL,
  note           TEXT,                                -- optionale Notiz des Redakteurs
  restored_from  INTEGER,                             -- Versionsnummer, aus der dieser Stand wiederhergestellt wurde
  schema_version INTEGER NOT NULL,                    -- Format des Snapshots (für spätere Änderungen)
  content_hash   TEXT    NOT NULL,                    -- SHA-256 des kanonischen Snapshots
  snapshot       JSONB   NOT NULL,
  pinned         BOOLEAN NOT NULL DEFAULT FALSE,      -- vom Aufräumen ausgenommen
  created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (element_type, element_id, version_number)
);
CREATE INDEX versions_element ON versions (element_type, element_id, version_number DESC);
CREATE INDEX versions_created ON versions (created_at);
