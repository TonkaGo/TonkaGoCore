-- +goose Up
-- Per-user table layouts: which columns a grid shows, in which order.
-- One row per user and grid key; a missing row means the grid default.
CREATE TABLE public.user_grid_prefs (
    user_id bigint NOT NULL REFERENCES public.users (id) ON DELETE CASCADE,
    grid_key text NOT NULL,
    columns jsonb NOT NULL DEFAULT '[]'::jsonb,
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, grid_key),
    CONSTRAINT user_grid_prefs_key_check CHECK (length(grid_key) BETWEEN 1 AND 64)
);

-- +goose Down
DROP TABLE public.user_grid_prefs;
