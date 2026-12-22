-- Saved grid filters. Every statement is bound to the owner.

-- name: ListUserGridFilters :many
SELECT id, grid, name, filter FROM user_grid_filters WHERE user_id = $1 ORDER BY grid, lower(name), id;

-- name: CountOtherUserGridFilters :one
SELECT count(*) FROM user_grid_filters WHERE user_id = $1 AND grid = $2 AND name <> $3;

-- name: UpsertUserGridFilter :one
INSERT INTO user_grid_filters (user_id, grid, name, filter)
VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id, grid, name) DO UPDATE SET filter = EXCLUDED.filter, updated_at = now()
RETURNING id, grid, name, filter;

-- name: DeleteUserGridFilter :execrows
DELETE FROM user_grid_filters WHERE user_id = $1 AND id = $2;
