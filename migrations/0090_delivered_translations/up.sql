-- +goose Up
-- The catalog text that was installed last. A text that differs from it was
-- edited here and survives updates.
ALTER TABLE public.translations ADD COLUMN IF NOT EXISTS delivered text;
ALTER TABLE public.studio_translations ADD COLUMN IF NOT EXISTS delivered text;
