-- +goose Up
-- Editor-style website settings: typed values (text, document link)
-- scoped per site with a global scope (site_id NULL), optional
-- language dimension. Readable server-side from templates, core,
-- bundles and controllers through the settings service; the admin
-- API needs settings.manage, and there is no public endpoint —
-- nothing leaks into JS or anonymous responses.
CREATE TABLE public.website_settings (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    site_id bigint REFERENCES public.sites (id) ON DELETE CASCADE,
    name text NOT NULL,
    type text NOT NULL DEFAULT 'text',
    language text,
    value text NOT NULL DEFAULT '',
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT website_settings_type_check CHECK (type = ANY (ARRAY['text', 'document'])),
    CONSTRAINT website_settings_name_check CHECK (length(btrim(name)) > 0)
);
CREATE UNIQUE INDEX website_settings_unique
    ON public.website_settings (site_id, name, COALESCE(language, ''))
    NULLS NOT DISTINCT;

-- +goose Down
DROP TABLE public.website_settings;
