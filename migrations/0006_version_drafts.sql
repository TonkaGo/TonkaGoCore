-- Autosave drafts: exactly one per element and user, not part of the
-- version history (`ARCHITECTURE_GO.md` §5.7, rule 3).

-- +goose Up

CREATE TABLE version_drafts (
  element_type TEXT   NOT NULL CHECK (element_type IN ('document','object','asset')),
  element_id   BIGINT NOT NULL,
  user_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  base_version INTEGER,                               -- Version, auf der der Entwurf aufbaut
  snapshot     JSONB  NOT NULL,
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (element_type, element_id, user_id)
);
