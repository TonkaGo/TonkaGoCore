-- +goose Up
-- The document list saves filters like the object and asset lists.
ALTER TABLE public.user_grid_filters DROP CONSTRAINT IF EXISTS user_grid_filters_grid_check;
ALTER TABLE public.user_grid_filters ADD CONSTRAINT user_grid_filters_grid_check CHECK (grid IN ('object', 'asset', 'document'));
