-- Thumbnail configurations (ARCHITECTURE.md §8) and focus-point storage
-- on assets.

-- +goose Up

CREATE TABLE thumbnail_configs (
  id      BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  name    TEXT NOT NULL UNIQUE,               -- 'thumb', 'teaser', 'hero'
  width   INTEGER NOT NULL,
  height  INTEGER NOT NULL,
  mode    TEXT NOT NULL DEFAULT 'focus' CHECK (mode IN ('focus','fit','stretch')),
  format  TEXT NOT NULL DEFAULT 'jpeg' CHECK (format IN ('jpeg','png')),
  quality INTEGER NOT NULL DEFAULT 82,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO thumbnail_configs (name, width, height, mode, format, quality) VALUES
  ('thumb', 400, 300, 'focus', 'jpeg', 82),
  ('teaser', 800, 600, 'focus', 'jpeg', 85);
