-- name: CreateUser :one
INSERT INTO users (username, email, password_hash, display_name, language, is_admin)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, username, email, password_hash, display_name, language,
          is_admin, active, last_login_at, created_at, updated_at, perspective, rail_pinned,
          twofa_email_enabled, password_login_disabled, open_tabs, persist_tabs, avatar_hash;

-- name: FindUserByID :one
SELECT id, username, email, password_hash, display_name, language,
       is_admin, active, last_login_at, created_at, updated_at, perspective, rail_pinned,
          twofa_email_enabled, password_login_disabled, open_tabs, persist_tabs, avatar_hash
FROM users WHERE id = $1;

-- name: FindUserByUsername :one
SELECT id, username, email, password_hash, display_name, language,
       is_admin, active, last_login_at, created_at, updated_at, perspective, rail_pinned,
          twofa_email_enabled, password_login_disabled, open_tabs, persist_tabs, avatar_hash
FROM users WHERE username = $1;

-- name: ListUsers :many
SELECT id, username, email, password_hash, display_name, language,
       is_admin, active, last_login_at, created_at, updated_at, perspective, rail_pinned,
          twofa_email_enabled, password_login_disabled, open_tabs, persist_tabs, avatar_hash
FROM users ORDER BY username;

-- name: UpdateUserPassword :execrows
UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1;

-- name: ChangeOwnPassword :execrows
UPDATE users SET password_hash = sqlc.arg(new_hash), updated_at = now()
WHERE id = sqlc.arg(id) AND password_hash = sqlc.arg(old_hash) AND active = true;

-- name: RecordUserLogin :execrows
UPDATE users SET last_login_at = now(), updated_at = now() WHERE id = $1;

-- name: UpdateUserProfile :one
UPDATE users SET email = $2, display_name = $3, language = $4, active = $5, updated_at = now()
WHERE id = $1
RETURNING id, username, email, password_hash, display_name, language,
          is_admin, active, last_login_at, created_at, updated_at, perspective, rail_pinned,
          twofa_email_enabled, password_login_disabled, open_tabs, persist_tabs, avatar_hash;

-- name: CountActiveAdmins :one
SELECT count(*) FROM users WHERE is_admin AND active;

-- name: UpdateOwnUserProfile :one
UPDATE users SET email = $2, display_name = $3, language = $4, updated_at = now()
WHERE id = $1 AND active = true
RETURNING id, username, email, password_hash, display_name, language,
          is_admin, active, last_login_at, created_at, updated_at, perspective, rail_pinned,
          twofa_email_enabled, password_login_disabled, open_tabs, persist_tabs, avatar_hash;

-- name: SetUserPerspective :execrows
UPDATE users SET perspective = $2, updated_at = now() WHERE id = $1;

-- name: GetUserPasswordHash :one
SELECT password_hash FROM users WHERE id = $1;

-- name: SetUserRailPinned :execrows
UPDATE users SET rail_pinned = $2, updated_at = now() WHERE id = $1;

-- name: SetUserOpenTabs :execrows
UPDATE users SET open_tabs = $2, persist_tabs = $3, updated_at = now() WHERE id = $1;

-- name: SetUserAvatar :execrows
WITH stored AS (
  INSERT INTO user_avatars (user_id, image, updated_at)
  SELECT u.id, sqlc.arg(image)::bytea, now() FROM users u WHERE u.id = sqlc.arg(id) AND u.active
  ON CONFLICT (user_id) DO UPDATE SET image = EXCLUDED.image, updated_at = EXCLUDED.updated_at
  RETURNING user_id
)
UPDATE users SET avatar_hash = sqlc.arg(hash), updated_at = now() WHERE users.id IN (SELECT stored.user_id FROM stored);

-- name: DeleteUserAvatar :execrows
WITH removed AS (DELETE FROM user_avatars WHERE user_id = $1)
UPDATE users SET avatar_hash = '', updated_at = now() WHERE id = $1;

-- name: GetUserAvatar :one
SELECT image FROM user_avatars WHERE user_id = $1;
