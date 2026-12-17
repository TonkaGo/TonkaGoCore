-- Per-user grid column layouts (which columns, which order).

-- name: ListUserGridPrefs :many
SELECT grid_key, columns FROM user_grid_prefs WHERE user_id = $1 ORDER BY grid_key;

-- name: UpsertUserGridPref :exec
INSERT INTO user_grid_prefs (user_id, grid_key, columns)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, grid_key) DO UPDATE SET columns = EXCLUDED.columns, updated_at = now();

-- name: DeleteUserGridPref :exec
DELETE FROM user_grid_prefs WHERE user_id = $1 AND grid_key = $2;
