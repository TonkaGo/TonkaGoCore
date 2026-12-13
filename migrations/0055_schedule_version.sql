-- +goose Up
-- Optional version pin for element schedules (ReferenceCMS-style planned
-- publishing of a specific version). NULL keeps the previous
-- behaviour: publish/unpublish the latest working state at due time.
ALTER TABLE element_schedules
    ADD COLUMN IF NOT EXISTS version_number integer;

COMMENT ON COLUMN element_schedules.version_number IS
    'Optional pinned version to publish at execution time; NULL = latest working state.';

-- +goose Down
ALTER TABLE element_schedules
    DROP COLUMN IF EXISTS version_number;
