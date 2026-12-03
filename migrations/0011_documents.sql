-- Sites (multi-site support), documents and their editables
-- (ARCHITECTURE.md §5.3, §12).

-- +goose Up

CREATE TABLE sites (
  id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  key              TEXT NOT NULL UNIQUE,          -- 'default', 'shop', ...
  name             TEXT NOT NULL,
  default_language TEXT REFERENCES languages(code)
);

INSERT INTO sites (key, name, default_language) VALUES ('default', 'Standard', 'de');

CREATE TABLE documents (
  id                   BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  site_id              BIGINT NOT NULL REFERENCES sites(id),
  parent_id            BIGINT REFERENCES documents(id),
  key                  TEXT NOT NULL,                 -- URL-Segment
  path                 TEXT NOT NULL UNIQUE,          -- '/de/ueber-uns'
  type                 TEXT NOT NULL CHECK (type IN ('page','snippet','link','folder')),
  template             TEXT,
  language             TEXT REFERENCES languages(code),
  translation_group_id BIGINT,                        -- gleiche Gruppe = Übersetzungen voneinander
  published            BOOLEAN NOT NULL DEFAULT FALSE,
  locked               BOOLEAN NOT NULL DEFAULT FALSE,
  sort_index           INTEGER NOT NULL DEFAULT 0,
  -- SEO
  seo_title            TEXT,
  seo_description      TEXT,
  seo_canonical        TEXT,
  seo_robots           TEXT,
  og_image_asset_id    BIGINT,
  -- Navigation
  nav_name             TEXT,
  nav_title            TEXT,
  nav_hidden           BOOLEAN NOT NULL DEFAULT FALSE,
  nav_target           TEXT,
  -- Link-Dokument
  link_target          TEXT,
  created_by           BIGINT REFERENCES users(id),
  created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (parent_id, key)
);

CREATE INDEX documents_path_prefix ON documents (path text_pattern_ops);
CREATE INDEX documents_translation ON documents (translation_group_id);
CREATE INDEX documents_site ON documents (site_id);

-- Inhalte der Editables (veröffentlichter Stand)
CREATE TABLE document_editables (
  document_id BIGINT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
  name        TEXT   NOT NULL,                        -- z. B. 'headline' oder 'sections:0.text'
  type        TEXT   NOT NULL,                        -- 'input','textarea','wysiwyg','image','link','block'
  data        JSONB  NOT NULL,
  PRIMARY KEY (document_id, name)
);

-- Arbeitsstand der Editables (noch nicht veröffentlicht)
CREATE TABLE document_editables_draft (
  document_id BIGINT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
  name        TEXT   NOT NULL,
  type        TEXT   NOT NULL,
  data        JSONB  NOT NULL,
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (document_id, name)
);
