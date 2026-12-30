-- name: ListNotifications :many
SELECT n.id, n.user_id, n.title, n.body, n.kind, n.read_at, n.created_at,
       ur.read_at AS user_read_at
FROM notifications n
LEFT JOIN user_notifications ur
  ON ur.notification_id = n.id AND ur.user_id = sqlc.arg('user_id')::bigint
WHERE (n.user_id = sqlc.arg('user_id')::bigint OR n.user_id IS NULL)
  AND ur.dismissed_at IS NULL
ORDER BY n.created_at DESC LIMIT 100;

-- name: InsertNotification :one
INSERT INTO notifications (user_id, title, body, kind)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: MarkNotificationRead :execrows
INSERT INTO user_notifications (user_id, notification_id, read_at)
SELECT sqlc.arg('user_id')::bigint, sqlc.arg('id')::bigint, now()
WHERE EXISTS (
    SELECT 1 FROM notifications
    WHERE id = sqlc.arg('id')::bigint
      AND (user_id = sqlc.arg('user_id')::bigint OR user_id IS NULL)
)
ON CONFLICT (user_id, notification_id) DO UPDATE SET read_at = now(), dismissed_at = NULL;

-- name: DismissNotification :execrows
INSERT INTO user_notifications (user_id, notification_id, dismissed_at)
SELECT sqlc.arg('user_id')::bigint, sqlc.arg('id')::bigint, now()
WHERE EXISTS (
    SELECT 1 FROM notifications
    WHERE id = sqlc.arg('id')::bigint
      AND (user_id = sqlc.arg('user_id')::bigint OR user_id IS NULL)
)
ON CONFLICT (user_id, notification_id) DO UPDATE SET dismissed_at = now();

-- name: CountUnreadNotifications :one
SELECT count(*) FROM notifications n
LEFT JOIN user_notifications ur
  ON ur.notification_id = n.id AND ur.user_id = sqlc.arg('user_id')::bigint
WHERE (n.user_id = sqlc.arg('user_id')::bigint OR n.user_id IS NULL)
  AND ur.dismissed_at IS NULL AND n.read_at IS NULL AND ur.read_at IS NULL;

-- name: DeleteNotification :execrows
DELETE FROM notifications WHERE id = $1 AND user_id = $2;

-- name: GetWorkflowState :one
SELECT * FROM element_workflow_states
WHERE element_kind = $1 AND element_id = $2 AND workflow = $3;

-- name: CompareAndSetWorkflowState :one
-- Compare-and-swap: on an existing row the place changes only when it
-- still equals from_place ($6), so two concurrent transitions read from
-- the same place cannot both apply. A fresh row inserts unconditionally
-- (its from_place is the initial place the service validated). No row is
-- returned when the stored place moved, which the caller maps to a conflict.
INSERT INTO element_workflow_states (element_kind, element_id, workflow, place, updated_by)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (element_kind, element_id, workflow)
DO UPDATE SET place = EXCLUDED.place, updated_by = EXCLUDED.updated_by, updated_at = now()
WHERE element_workflow_states.place = $6
RETURNING element_kind, element_id, workflow, place, updated_by, updated_at;

-- name: DeleteWorkflowStates :execrows
DELETE FROM element_workflow_states WHERE element_kind = $1 AND element_id = $2;
