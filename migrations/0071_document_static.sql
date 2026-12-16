-- +goose Up
-- Per-document static page generation (reference-style settings):
-- enabled flag, lifetime in minutes (0 = regenerate only on
-- publish), last generation timestamp (null = never generated).
ALTER TABLE public.documents ADD COLUMN static_enabled boolean NOT NULL DEFAULT false;
ALTER TABLE public.documents ADD COLUMN static_lifetime_minutes integer NOT NULL DEFAULT 0;
ALTER TABLE public.documents ADD COLUMN static_generated_at timestamp with time zone;

-- +goose Down
ALTER TABLE public.documents DROP COLUMN static_generated_at;
ALTER TABLE public.documents DROP COLUMN static_lifetime_minutes;
ALTER TABLE public.documents DROP COLUMN static_enabled;
