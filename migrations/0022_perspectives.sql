-- Perspectives (ReferenceCMS essence): every user gets a default studio
-- area ('content' or 'admin'); admins can still switch freely.

-- +goose Up

ALTER TABLE users ADD COLUMN IF NOT EXISTS perspective TEXT NOT NULL DEFAULT 'content'
    CHECK (perspective IN ('content','admin'));
