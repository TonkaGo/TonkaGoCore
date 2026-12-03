-- name: RenameObject :one
UPDATE objects SET key = $2, path = $3, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: SetObjectLocked :one
UPDATE objects SET locked = $2, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateClassIdentity :one
UPDATE object_classes SET name = $2, group_name = $3, updated_at = now()
WHERE id = $1
RETURNING *;
