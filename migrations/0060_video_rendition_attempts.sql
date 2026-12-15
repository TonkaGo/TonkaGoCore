-- +goose Up
-- Render attempt counter per video rendition: automatic retries stop
-- after a bounded number of attempts (manual renders reset it), so a
-- permanently failing transcode cannot loop forever via polling.
ALTER TABLE public.video_renditions ADD COLUMN attempts integer NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE public.video_renditions DROP COLUMN attempts;
