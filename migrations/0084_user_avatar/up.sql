-- +goose Up
-- The picture lives in its own table, so user lists never load it. The hash
-- in users says whether there is one and changes with every new picture.
ALTER TABLE public.users ADD COLUMN IF NOT EXISTS avatar_hash text DEFAULT ''::text NOT NULL;
CREATE TABLE IF NOT EXISTS public.user_avatars (
    user_id bigint PRIMARY KEY REFERENCES public.users(id) ON DELETE CASCADE,
    image bytea NOT NULL CHECK (octet_length(image) <= 1048576),
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);
