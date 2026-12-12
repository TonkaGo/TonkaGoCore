-- +goose Up
-- Quantity value units (ReferenceCMS Mengenwerte): named units with
-- abbreviation, long name, base unit and conversion factor/offset
-- to that base (base = value * factor + offset). The
-- 'quantityvalue' field type stores {value, unit} where unit is
-- the abbreviation of a row here.
CREATE TABLE IF NOT EXISTS quantity_values (
    id            text PRIMARY KEY,
    abbreviation  text NOT NULL DEFAULT '',
    name          text NOT NULL DEFAULT '',
    base_unit     text NOT NULL DEFAULT '',
    factor        double precision NOT NULL DEFAULT 1,
    "offset"      double precision NOT NULL DEFAULT 0,
    converter     text NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS quantity_values;
