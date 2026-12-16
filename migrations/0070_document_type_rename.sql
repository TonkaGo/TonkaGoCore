-- +goose Up
-- Rename the page document type to "document" and the page template
-- directory site/pages/ to site/documents/ (product decision: one
-- consistent Document naming everywhere; single-tenant install, no
-- compatibility shims). Snapshots in versions/version_drafts and
-- recycle-bin payloads are rewritten along; their stored content
-- hashes go stale until the next save recomputes them (restore
-- paths do not verify the hash).
ALTER TABLE public.documents DROP CONSTRAINT documents_type_check;
UPDATE public.documents SET type = 'document' WHERE type = 'page';
ALTER TABLE public.documents ADD CONSTRAINT documents_type_check CHECK ((type = ANY (ARRAY['document'::text, 'snippet'::text, 'link'::text, 'folder'::text, 'email'::text])));
UPDATE public.documents SET template = 'site/documents/' || substr(template, 12) WHERE template LIKE 'site/pages/%';
UPDATE public.versions SET snapshot = replace(replace(snapshot::text, '"type": "page"', '"type": "document"'), 'site/pages/', 'site/documents/')::jsonb WHERE snapshot::text LIKE '%"type": "page"%' OR snapshot::text LIKE '%site/pages/%';
UPDATE public.version_drafts SET snapshot = replace(replace(snapshot::text, '"type": "page"', '"type": "document"'), 'site/pages/', 'site/documents/')::jsonb WHERE snapshot::text LIKE '%"type": "page"%' OR snapshot::text LIKE '%site/pages/%';
UPDATE public.recycle_bin SET element_type = 'document' WHERE element_kind = 'document' AND element_type = 'page';
UPDATE public.recycle_bin SET payload = replace(replace(payload::text, '"type": "page"', '"type": "document"'), 'site/pages/', 'site/documents/')::jsonb WHERE payload::text LIKE '%"type": "page"%' OR payload::text LIKE '%site/pages/%';

-- +goose Down
ALTER TABLE public.documents DROP CONSTRAINT documents_type_check;
UPDATE public.documents SET type = 'page' WHERE type = 'document';
ALTER TABLE public.documents ADD CONSTRAINT documents_type_check CHECK ((type = ANY (ARRAY['page'::text, 'snippet'::text, 'link'::text, 'folder'::text, 'email'::text])));
UPDATE public.documents SET template = 'site/pages/' || substr(template, 16) WHERE template LIKE 'site/documents/%';
UPDATE public.versions SET snapshot = replace(replace(snapshot::text, '"type": "document"', '"type": "page"'), 'site/documents/', 'site/pages/')::jsonb WHERE snapshot::text LIKE '%"type": "document"%' OR snapshot::text LIKE '%site/documents/%';
UPDATE public.version_drafts SET snapshot = replace(replace(snapshot::text, '"type": "document"', '"type": "page"'), 'site/documents/', 'site/pages/')::jsonb WHERE snapshot::text LIKE '%"type": "document"%' OR snapshot::text LIKE '%site/documents/%';
UPDATE public.recycle_bin SET element_type = 'page' WHERE element_kind = 'document' AND element_type = 'document';
UPDATE public.recycle_bin SET payload = replace(replace(payload::text, '"type": "document"', '"type": "page"'), 'site/documents/', 'site/pages/')::jsonb WHERE payload::text LIKE '%"type": "document"%' OR payload::text LIKE '%site/documents/%';
