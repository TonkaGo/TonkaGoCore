-- +goose Up
-- One row per saved filter; only its owner reads or changes it.
CREATE TABLE IF NOT EXISTS public.user_grid_filters (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    grid text NOT NULL CHECK (grid IN ('object', 'asset')),
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    filter jsonb NOT NULL DEFAULT '{}'::jsonb,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    UNIQUE (user_id, grid, name)
);
