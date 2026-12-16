-- +goose Up
-- Content references: internal links found in document editables
-- (link fields and rich-text hrefs), indexed per document and scope so
-- that moving a target can find and update every source.
CREATE TABLE public.content_references (
    document_id bigint NOT NULL REFERENCES public.documents(id) ON DELETE CASCADE,
    scope text NOT NULL CHECK (scope IN ('live', 'draft')),
    field_name text NOT NULL,
    target_type text NOT NULL CHECK (target_type IN ('document', 'asset')),
    target_id bigint NOT NULL CHECK (target_id > 0),
    PRIMARY KEY (document_id, scope, field_name, target_type, target_id)
);

CREATE INDEX content_references_target ON public.content_references (target_type, target_id);

-- +goose Down
DROP TABLE IF EXISTS public.content_references;
