-- +goose Up
-- Time-limited links to a page preview or a file for people without an
-- account. Only the hash of the token is stored.
CREATE TABLE IF NOT EXISTS public.share_links (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    token_hash text NOT NULL UNIQUE,
    document_id bigint REFERENCES public.documents(id) ON DELETE CASCADE,
    asset_id bigint REFERENCES public.assets(id) ON DELETE CASCADE,
    label text NOT NULL DEFAULT '' CHECK (char_length(label) <= 120),
    password_hash text NOT NULL DEFAULT '',
    created_by bigint NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    uses bigint NOT NULL DEFAULT 0,
    last_used_at timestamp with time zone,
    CHECK (num_nonnulls(document_id, asset_id) = 1)
);
CREATE INDEX IF NOT EXISTS share_links_document_idx ON public.share_links (document_id) WHERE document_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS share_links_asset_idx ON public.share_links (asset_id) WHERE asset_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS share_links_created_by_idx ON public.share_links (created_by);
CREATE INDEX IF NOT EXISTS share_links_expires_idx ON public.share_links (expires_at);
