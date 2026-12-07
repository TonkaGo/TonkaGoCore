-- +goose Up
ALTER TABLE versions ADD COLUMN actor_kind TEXT
    CHECK (actor_kind IS NULL OR (actor_kind = 'system' AND user_id IS NULL));
