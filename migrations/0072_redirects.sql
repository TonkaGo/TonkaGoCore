-- +goose Up
-- ReferenceCMS-style redirects: source types (path, whole URI, auto-created
-- on document moves), cross-site targets, priority, regex matching,
-- passthrough (serve the target content without URL change), active
-- flag and expiry date. Status codes extend to the redirect family.
ALTER TABLE public.redirects ADD COLUMN source_type text NOT NULL DEFAULT 'path';
ALTER TABLE public.redirects ADD COLUMN target_site_id bigint;
ALTER TABLE public.redirects ADD COLUMN priority integer NOT NULL DEFAULT 1;
ALTER TABLE public.redirects ADD COLUMN is_regex boolean NOT NULL DEFAULT false;
ALTER TABLE public.redirects ADD COLUMN passthrough boolean NOT NULL DEFAULT false;
ALTER TABLE public.redirects ADD COLUMN active boolean NOT NULL DEFAULT true;
ALTER TABLE public.redirects ADD COLUMN expires_at timestamp with time zone;
ALTER TABLE public.redirects DROP CONSTRAINT redirects_status_code_check;
ALTER TABLE public.redirects ADD CONSTRAINT redirects_status_code_check
    CHECK (status_code = ANY (ARRAY[301, 302, 303, 307, 308]));
ALTER TABLE public.redirects ADD CONSTRAINT redirects_source_type_check
    CHECK (source_type = ANY (ARRAY['path', 'uri', 'auto']));
CREATE INDEX redirects_lookup_idx
    ON public.redirects (site_id, active, priority DESC);

-- +goose Down
DROP INDEX IF EXISTS public.redirects_lookup_idx;
ALTER TABLE public.redirects DROP CONSTRAINT redirects_source_type_check;
ALTER TABLE public.redirects DROP CONSTRAINT redirects_status_code_check;
ALTER TABLE public.redirects ADD CONSTRAINT redirects_status_code_check
    CHECK (status_code = ANY (ARRAY[301, 302]));
ALTER TABLE public.redirects
    DROP COLUMN IF EXISTS expires_at,
    DROP COLUMN IF EXISTS active,
    DROP COLUMN IF EXISTS passthrough,
    DROP COLUMN IF EXISTS is_regex,
    DROP COLUMN IF EXISTS priority,
    DROP COLUMN IF EXISTS target_site_id,
    DROP COLUMN IF EXISTS source_type;
