-- +goose Up
-- Per-class display icon (material symbol name, "" = default).
ALTER TABLE public.object_classes ADD COLUMN icon text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE public.object_classes DROP COLUMN icon;
