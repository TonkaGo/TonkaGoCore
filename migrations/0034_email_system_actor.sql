-- +goose Up
ALTER TABLE email_log ADD COLUMN actor_kind TEXT
    CHECK (actor_kind IS NULL OR (actor_kind = 'system' AND sent_by IS NULL));
