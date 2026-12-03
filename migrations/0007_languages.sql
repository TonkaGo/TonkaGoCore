-- Languages of the CMS (ARCHITECTURE.md §5.2): the default language is
-- seeded so existing localized data ("de") stays valid.

-- +goose Up

CREATE TABLE languages (
  code       TEXT PRIMARY KEY,        -- 'de', 'en', 'fr' ...
  name       TEXT NOT NULL,
  is_default BOOLEAN NOT NULL DEFAULT FALSE,
  active     BOOLEAN NOT NULL DEFAULT TRUE,
  fallback   TEXT REFERENCES languages(code)
);

INSERT INTO languages (code, name, is_default, active) VALUES ('de', 'Deutsch', TRUE, TRUE);
