-- +goose Up
ALTER TABLE public.sites ADD COLUMN IF NOT EXISTS mail_profile text NOT NULL DEFAULT '';
