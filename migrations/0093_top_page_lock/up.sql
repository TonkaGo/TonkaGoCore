-- +goose Up
-- The page at / is the root of the page tree and always stays locked.
UPDATE public.documents SET locked = TRUE WHERE path = '/' AND NOT locked;
