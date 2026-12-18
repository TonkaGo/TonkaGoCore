-- +goose Up
-- Event bus outbox: every after-event (element mutations, forms, mail,
-- 404, search without hits, logins, failed jobs, custom events of
-- controllers and bundles) is written here first. A delivery worker
-- hands the rows to the subscribers in id order; event_cursors keeps
-- each subscriber's position, so delivery survives restarts and a slow
-- subscriber never loses events (at-least-once).
CREATE TABLE public.event_log (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL,
    kind text NOT NULL DEFAULT '',
    element_id bigint NOT NULL DEFAULT 0,
    path text NOT NULL DEFAULT '',
    user_id bigint NOT NULL DEFAULT 0,
    source text NOT NULL DEFAULT 'core',
    origin text NOT NULL DEFAULT '',
    depth integer NOT NULL DEFAULT 0,
    security boolean NOT NULL DEFAULT false,
    data jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    CONSTRAINT event_log_name_check CHECK (name ~ '^[a-z][a-z0-9_]*(\.[a-z0-9_-]+){1,5}$')
);

CREATE INDEX event_log_created_idx ON public.event_log (created_at);
CREATE INDEX event_log_name_idx ON public.event_log (name, id DESC);
CREATE INDEX event_log_element_idx ON public.event_log (kind, element_id, id DESC) WHERE element_id > 0;

CREATE TABLE public.event_cursors (
    subscriber text PRIMARY KEY,
    last_id bigint NOT NULL DEFAULT 0,
    failures integer NOT NULL DEFAULT 0,
    last_error text NOT NULL DEFAULT '',
    retry_at timestamp with time zone,
    updated_at timestamp with time zone NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS public.event_cursors;
DROP TABLE IF EXISTS public.event_log;
