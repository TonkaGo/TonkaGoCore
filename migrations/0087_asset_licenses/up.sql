-- +goose Up
-- Files with the same content are found by their checksum.
CREATE INDEX IF NOT EXISTS assets_checksum_idx ON public.assets (checksum) WHERE type <> 'folder';

-- Which end of a licence was already announced ("soon" or "expired").
CREATE TABLE IF NOT EXISTS public.asset_license_notices (
    asset_id bigint NOT NULL REFERENCES public.assets(id) ON DELETE CASCADE,
    stage text NOT NULL CHECK (stage IN ('soon', 'expired')),
    license_until text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    PRIMARY KEY (asset_id, stage)
);
