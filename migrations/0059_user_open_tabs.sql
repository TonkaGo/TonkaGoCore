-- +goose Up
-- Persisted studio tabs per user: the workspace stores its open tab
-- list (kind/ref/title in display order + active key) so a reload
-- restores the previous workspace when persist_tabs is on.
ALTER TABLE public.users
  ADD COLUMN open_tabs jsonb NOT NULL DEFAULT '{"tabs": [], "active": ""}'::jsonb,
  ADD COLUMN persist_tabs boolean NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE public.users
  DROP COLUMN persist_tabs,
  DROP COLUMN open_tabs;
