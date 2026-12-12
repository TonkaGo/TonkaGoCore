-- +goose Up
-- Named select option lists (ReferenceCMS Select Options): reusable
-- value/label lists that class fields of type select/multiselect
-- can reference via options_provider instead of carrying static
-- options per field.
CREATE TABLE IF NOT EXISTS select_options (
    key        text PRIMARY KEY,
    title      text NOT NULL DEFAULT '',
    options    jsonb NOT NULL DEFAULT '[]'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS select_options;
