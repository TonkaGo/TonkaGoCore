-- +goose Up
-- Field collections gain the same grouping + display icon as
-- object classes (ReferenceCMS-style basic settings).
ALTER TABLE public.field_collections ADD COLUMN group_name text NOT NULL DEFAULT '';
ALTER TABLE public.field_collections ADD COLUMN icon text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE public.field_collections DROP COLUMN icon;
ALTER TABLE public.field_collections DROP COLUMN group_name;
