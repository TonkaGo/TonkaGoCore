-- +goose Up
ALTER TABLE sites ADD COLUMN is_default BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE sites ADD COLUMN revision BIGINT NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX sites_one_default ON sites (is_default) WHERE is_default;
CREATE UNIQUE INDEX sites_unique_root ON sites (root_document_id) WHERE root_document_id IS NOT NULL;

CREATE TABLE site_domains (
  domain TEXT PRIMARY KEY,
  site_id BIGINT NOT NULL REFERENCES sites(id) ON DELETE CASCADE
);
INSERT INTO site_domains (domain, site_id)
SELECT lower(trim(domain)), sites.id
FROM sites CROSS JOIN LATERAL unnest(sites.domains) AS domain;
