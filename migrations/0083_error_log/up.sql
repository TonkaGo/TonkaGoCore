-- +goose Up
-- One row per distinct message and day; repetitions only raise the count.
CREATE TABLE IF NOT EXISTS public.error_log (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    day date NOT NULL,
    fingerprint text NOT NULL,
    level text NOT NULL CHECK (level IN ('warning', 'error')),
    message text NOT NULL,
    source text DEFAULT ''::text NOT NULL,
    details jsonb DEFAULT '{}'::jsonb NOT NULL,
    count bigint DEFAULT 1 NOT NULL,
    first_seen timestamp with time zone NOT NULL,
    last_seen timestamp with time zone NOT NULL,
    UNIQUE (day, fingerprint)
);
CREATE INDEX IF NOT EXISTS error_log_last_seen_idx ON public.error_log USING btree (last_seen DESC, id DESC);
