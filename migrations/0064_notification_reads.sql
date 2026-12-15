-- +goose Up
-- Per-user read/dismiss state for notifications: broadcasts
-- (user_id NULL) are shared rows, so "mark read" and "dismiss"
-- must be tracked per user instead of mutating the shared row.
CREATE TABLE public.user_notifications (
    user_id bigint NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    notification_id bigint NOT NULL REFERENCES public.notifications(id) ON DELETE CASCADE,
    read_at timestamptz,
    dismissed_at timestamptz,
    PRIMARY KEY (user_id, notification_id)
);

CREATE INDEX user_notifications_notification ON public.user_notifications USING btree (notification_id);

-- +goose Down
DROP TABLE public.user_notifications;
