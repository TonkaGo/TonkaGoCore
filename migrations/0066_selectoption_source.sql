-- +goose Up
-- Class-sourced select options: instead of fixed values, the
-- list resolves published objects of a class (optionally
-- filtered), showing one field of each object as the label
-- while the object ID is the stored value.
ALTER TABLE public.select_options ADD COLUMN source_class_key text NOT NULL DEFAULT '';
ALTER TABLE public.select_options ADD COLUMN source_field text NOT NULL DEFAULT '';
ALTER TABLE public.select_options ADD COLUMN source_filter jsonb NOT NULL DEFAULT '{}'::jsonb;

-- +goose Down
ALTER TABLE public.select_options DROP COLUMN source_filter;
ALTER TABLE public.select_options DROP COLUMN source_field;
ALTER TABLE public.select_options DROP COLUMN source_class_key;
