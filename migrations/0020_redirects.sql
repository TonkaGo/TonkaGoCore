-- Redirects: host-scoped source → target redirects, evaluated by the
-- public router before the document resolution (ReferenceCMS-style).

-- +goose Up

CREATE TABLE IF NOT EXISTS redirects (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    site_id     BIGINT REFERENCES sites (id) ON DELETE SET NULL,
    source      TEXT NOT NULL,
    target      TEXT NOT NULL,
    status_code SMALLINT NOT NULL DEFAULT 301 CHECK (status_code IN (301, 302)),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (site_id, source)
);
