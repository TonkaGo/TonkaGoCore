-- +goose Up
-- Website settings can link assets and objects as well as documents:
-- the value holds the element id (like the existing document type).
ALTER TABLE public.website_settings DROP CONSTRAINT website_settings_type_check;
ALTER TABLE public.website_settings
    ADD CONSTRAINT website_settings_type_check CHECK (type = ANY (ARRAY['text', 'document', 'asset', 'object']));

-- +goose Down
DELETE FROM public.website_settings WHERE type IN ('asset', 'object');
ALTER TABLE public.website_settings DROP CONSTRAINT website_settings_type_check;
ALTER TABLE public.website_settings
    ADD CONSTRAINT website_settings_type_check CHECK (type = ANY (ARRAY['text', 'document']));
