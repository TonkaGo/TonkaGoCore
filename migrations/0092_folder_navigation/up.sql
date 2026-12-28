-- +goose Up
-- Folders no longer need to be published to appear in the menu. Folders
-- that were left out so far stay hidden until an editor shows them.
UPDATE public.documents SET nav_hidden = TRUE WHERE type = 'folder' AND NOT published AND NOT nav_hidden;
