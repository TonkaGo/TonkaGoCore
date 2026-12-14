-- +goose Up
-- Default video thumbnail config ("poster"): without at least one
-- config the studio never requests a poster rendition, so video
-- previews never render. Mirrors the image thumbnail seeds (0001).
INSERT INTO public.video_thumbnail_configs (name, width, height, mode, format, quality, high_resolution, frame_time, poster_format)
SELECT 'poster', 1280, 0, 'fit', 'auto', 82, 1, 1, 'jpeg'
WHERE NOT EXISTS (SELECT 1 FROM public.video_thumbnail_configs WHERE name = 'poster');

-- +goose Down
DELETE FROM public.video_thumbnail_configs WHERE name = 'poster';
