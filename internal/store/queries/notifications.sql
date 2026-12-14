-- name: ListNotifications :many
SELECT * FROM notifications WHERE user_id = $1 OR user_id IS NULL
ORDER BY created_at DESC LIMIT 100;

-- name: InsertNotification :one
INSERT INTO notifications (user_id, title, body, kind)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: MarkNotificationRead :execrows
-- Own entries only: broadcast rows (user_id IS NULL) carry no
-- per-user read state and stay immutable through user endpoints.
UPDATE notifications SET read_at = now()
WHERE id = $1 AND read_at IS NULL AND user_id = $2;

-- name: CountUnreadNotifications :one
SELECT count(*) FROM notifications
WHERE (user_id = $1 OR user_id IS NULL) AND read_at IS NULL;

-- name: DeleteNotification :execrows
DELETE FROM notifications WHERE id = $1 AND user_id = $2;

-- name: GetWorkflowState :one
SELECT * FROM element_workflow_states
WHERE element_kind = $1 AND element_id = $2 AND workflow = $3;

-- name: UpsertWorkflowState :one
INSERT INTO element_workflow_states (element_kind, element_id, workflow, place, updated_by)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (element_kind, element_id, workflow)
DO UPDATE SET place = EXCLUDED.place, updated_by = EXCLUDED.updated_by, updated_at = now()
RETURNING element_kind, element_id, workflow, place, updated_by, updated_at;

-- name: DeleteWorkflowStates :execrows
DELETE FROM element_workflow_states WHERE element_kind = $1 AND element_id = $2;
