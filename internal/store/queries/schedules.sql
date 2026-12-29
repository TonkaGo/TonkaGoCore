-- name: ListElementSchedules :many
SELECT * FROM element_schedules
WHERE element_kind = $1 AND element_id = $2
ORDER BY scheduled_at;

-- name: InsertElementSchedule :one
INSERT INTO element_schedules (element_kind, element_id, action, scheduled_at, user_id, version_number)
VALUES ($1, $2, $3, $4, $5, sqlc.narg('version_number'))
RETURNING *;

-- name: UpdateElementSchedule :one
UPDATE element_schedules SET
    action = $4::text,
    scheduled_at = $5::timestamptz,
    version_number = sqlc.narg('version_number'),
    user_id = sqlc.arg('user_id')
WHERE id = $1 AND element_kind = $2 AND element_id = $3 AND executed_at IS NULL
RETURNING *;

-- name: DeleteElementSchedule :execrows
DELETE FROM element_schedules
WHERE id = $1 AND element_kind = $2 AND element_id = $3;

-- name: DeleteSchedulesForElement :execrows
DELETE FROM element_schedules
WHERE element_kind = $1 AND element_id = $2;

-- name: ListDueSchedules :many
SELECT * FROM element_schedules
WHERE executed_at IS NULL AND scheduled_at <= now()
ORDER BY scheduled_at
LIMIT sqlc.arg('max_rows')::int;

-- name: MarkScheduleExecuted :exec
UPDATE element_schedules
SET executed_at = now(), error = $2
WHERE id = $1;
