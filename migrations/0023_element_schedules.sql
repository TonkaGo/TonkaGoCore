-- Element schedules (ReferenceCMS-style planned publishing): publish and
-- unpublish actions executed by a background dispatcher. Assets carry
-- no published state, so only documents and objects are schedulable.

-- +goose Up
CREATE TABLE element_schedules (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    element_kind TEXT NOT NULL CHECK (element_kind IN ('document', 'object')),
    element_id   BIGINT NOT NULL,
    action       TEXT NOT NULL CHECK (action IN ('publish', 'unpublish')),
    scheduled_at TIMESTAMPTZ NOT NULL,
    user_id      BIGINT REFERENCES users(id) ON DELETE SET NULL,
    executed_at  TIMESTAMPTZ,
    error        TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX element_schedules_due
    ON element_schedules (scheduled_at)
    WHERE executed_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS element_schedules;
