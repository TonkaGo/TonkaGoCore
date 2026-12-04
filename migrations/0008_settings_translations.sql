-- System settings (key-value) and shared translation texts
-- (ARCHITECTURE.md §5.6, §15).

-- +goose Up

CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value JSONB NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO settings (key, value) VALUES
  ('date_format', '"d.m.Y"'),
  ('site_name', '"TonkaGo"');

CREATE TABLE translations (
  key      TEXT NOT NULL,
  language TEXT NOT NULL REFERENCES languages(code) ON DELETE CASCADE,
  text     TEXT NOT NULL,
  PRIMARY KEY (key, language)
);
