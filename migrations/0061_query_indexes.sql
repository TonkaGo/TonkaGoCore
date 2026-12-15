-- +goose Up
-- Navigation/tree queries filter documents by site + parent (+ published,
-- ordered by sort_index); the squash only had path-prefix and single-column
-- site indexes, so large trees seq-scanned. Composite index serves the
-- exact access path.
CREATE INDEX documents_parent ON public.documents USING btree (site_id, parent_id, published, sort_index);

-- Studio grid parent-folder filters and subtree lookups match object paths
-- by prefix; documents/assets already carry text_pattern_ops path indexes,
-- objects did not.
CREATE INDEX objects_path_prefix ON public.objects USING btree (path text_pattern_ops);

-- +goose Down
DROP INDEX public.objects_path_prefix;
DROP INDEX public.documents_parent;
