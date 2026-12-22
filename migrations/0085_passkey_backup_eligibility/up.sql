-- +goose Up
-- NULL identifies a credential registered before eligibility was recorded.
ALTER TABLE public.passkeys ADD COLUMN IF NOT EXISTS backup_eligible boolean;
