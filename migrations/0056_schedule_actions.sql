-- +goose Up
-- ReferenceCMS-style schedule actions: besides publish/unpublish the
-- dispatcher can delete the element or publish a pinned version.
ALTER TABLE element_schedules
    DROP CONSTRAINT IF EXISTS element_schedules_action_check;

ALTER TABLE element_schedules
    ADD CONSTRAINT element_schedules_action_check
    CHECK (action = ANY (ARRAY['publish'::text, 'unpublish'::text, 'delete'::text, 'publish_version'::text]));

-- +goose Down
ALTER TABLE element_schedules
    DROP CONSTRAINT IF EXISTS element_schedules_action_check;

ALTER TABLE element_schedules
    ADD CONSTRAINT element_schedules_action_check
    CHECK (action = ANY (ARRAY['publish'::text, 'unpublish'::text]));
