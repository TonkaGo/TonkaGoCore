-- Asset version kinds for replace + recycle bin restore (the CHECK
-- constraint of 0009 allowed only upload/edit/metadata).

-- +goose Up

ALTER TABLE asset_versions DROP CONSTRAINT IF EXISTS asset_versions_kind_check;
ALTER TABLE asset_versions ADD CONSTRAINT asset_versions_kind_check
  CHECK (kind IN ('upload','edit','metadata','replace','restore'));

-- +goose Down

ALTER TABLE asset_versions DROP CONSTRAINT IF EXISTS asset_versions_kind_check;
ALTER TABLE asset_versions ADD CONSTRAINT asset_versions_kind_check
  CHECK (kind IN ('upload','edit','metadata'));
