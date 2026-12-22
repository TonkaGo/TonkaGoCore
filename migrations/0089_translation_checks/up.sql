-- +goose Up
-- The source state that a translation was last checked against. A
-- different content hash of the source means that it is outdated.
CREATE TABLE IF NOT EXISTS public.translation_checks (
    document_id bigint PRIMARY KEY REFERENCES public.documents(id) ON DELETE CASCADE,
    source_id bigint NOT NULL REFERENCES public.documents(id) ON DELETE CASCADE,
    source_hash text NOT NULL,
    checked_by bigint REFERENCES public.users(id) ON DELETE SET NULL,
    checked_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE INDEX IF NOT EXISTS translation_checks_source_idx ON public.translation_checks (source_id);
