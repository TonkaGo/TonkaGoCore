-- +goose Up
-- Named routes (like Pimcore's static routes): a pattern with
-- placeholders such as /news/{id} points at a document whose template
-- and controller render the page. Templates build links by name
-- ({{ .Doc.Route "news_detail" (dict "id" 5) }}); the placeholder
-- values reach the controller as parameters. A route points at a
-- document, or — without any document in the backend — at a page
-- controller and/or a view template (shop pages, listings, detail pages).
CREATE TABLE public.static_routes (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    site_id bigint REFERENCES public.sites (id) ON DELETE CASCADE,
    name text NOT NULL,
    pattern text NOT NULL,
    -- Pimcore style: with variables the pattern is a regular expression
    -- whose groups are named by the comma separated variables; reverse
    -- is the template links are built from (/news/%id/%slug).
    variables text NOT NULL DEFAULT '',
    reverse text NOT NULL DEFAULT '',
    document_id bigint REFERENCES public.documents (id) ON DELETE CASCADE,
    controller text NOT NULL DEFAULT '',
    view text NOT NULL DEFAULT '',
    priority integer NOT NULL DEFAULT 1,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    CONSTRAINT static_routes_name_check CHECK (name ~ '^[a-z0-9][a-z0-9_.-]{0,63}$'),
    CONSTRAINT static_routes_pattern_check CHECK (variables <> '' OR left(pattern, 1) = '/'),
    CONSTRAINT static_routes_target_check CHECK (document_id IS NOT NULL OR controller <> '' OR view <> '')
);

CREATE UNIQUE INDEX static_routes_name_idx ON public.static_routes (COALESCE(site_id, 0), name);

-- +goose Down
DROP TABLE public.static_routes;
