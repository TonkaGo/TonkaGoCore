-- +goose Up
-- Substring searches (ILIKE '%q%') on keys and paths seq-scan without
-- trigram indexes; at large data volumes the studio search and grid
-- filters need them. Requires the pg_trgm extension (the migration
-- user needs CREATE EXTENSION rights, true for the bundled
-- postgres image; on managed Postgres allowlist pg_trgm first).
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE INDEX documents_path_trgm ON public.documents USING gin (path gin_trgm_ops);
CREATE INDEX assets_path_trgm ON public.assets USING gin (path gin_trgm_ops);
CREATE INDEX objects_key_trgm ON public.objects USING gin (key gin_trgm_ops);
CREATE INDEX objects_path_trgm ON public.objects USING gin (path gin_trgm_ops);
CREATE INDEX objects_data_text_trgm ON public.objects USING gin ((data::text) gin_trgm_ops);
CREATE INDEX object_versions_snapshot_trgm ON public.versions USING gin ((snapshot::text) gin_trgm_ops) WHERE element_type = 'object';

-- +goose Down
DROP INDEX public.object_versions_snapshot_trgm;
DROP INDEX public.objects_data_text_trgm;
DROP INDEX public.objects_path_trgm;
DROP INDEX public.objects_key_trgm;
DROP INDEX public.assets_path_trgm;
DROP INDEX public.documents_path_trgm;
-- The pg_trgm extension intentionally stays (other indexes or
-- operators may depend on it; dropping it is an operator decision).
