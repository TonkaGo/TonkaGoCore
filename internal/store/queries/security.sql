-- name: CreateAuthIdentity :one
INSERT INTO auth_identities (user_id, provider, subject, email)
VALUES ($1, $2, $3, $4)
RETURNING id, user_id, provider, subject, email, created_at, updated_at;

-- name: FindAuthIdentity :one
SELECT id, user_id, provider, subject, email, created_at, updated_at
FROM auth_identities WHERE provider = $1 AND subject = $2;

-- name: ListAuthIdentities :many
SELECT id, user_id, provider, subject, email, created_at, updated_at
FROM auth_identities WHERE user_id = $1 ORDER BY provider, subject;

-- name: DeleteAuthIdentity :execrows
DELETE FROM auth_identities WHERE id = $1 AND user_id = $2;

-- name: CreatePasskey :one
INSERT INTO passkeys (id, user_id, public_key, sign_count, name, transports, backup_eligible)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, user_id, public_key, sign_count, name, transports, created_at, last_used_at, backup_eligible;

-- name: FindPasskey :one
SELECT id, user_id, public_key, sign_count, name, transports, created_at, last_used_at, backup_eligible
FROM passkeys WHERE id = $1;

-- name: ListPasskeys :many
SELECT id, user_id, public_key, sign_count, name, transports, created_at, last_used_at, backup_eligible
FROM passkeys WHERE user_id = $1 ORDER BY created_at;

-- name: UpdatePasskeyUse :execrows
UPDATE passkeys SET sign_count = $2, last_used_at = now(), backup_eligible = $3
WHERE id = $1 AND (sign_count = 0 OR sign_count < $2)
  AND (backup_eligible IS NULL OR backup_eligible = $3);

-- name: DeletePasskey :execrows
DELETE FROM passkeys WHERE id = $1 AND user_id = $2;

-- name: CreateLoginChallenge :one
INSERT INTO login_challenges (user_id, kind, payload, expires_at)
VALUES ($1, $2, $3, $4)
RETURNING id, user_id, kind, payload, attempts, expires_at, created_at;

-- name: LatestLoginChallenge :one
SELECT id, user_id, kind, payload, attempts, expires_at, created_at
FROM login_challenges
WHERE user_id = $1 AND kind = $2 AND expires_at > now()
ORDER BY created_at DESC LIMIT 1;

-- name: IncLoginChallengeAttempts :one
UPDATE login_challenges SET attempts = attempts + 1
WHERE id = $1 AND attempts < 5 AND expires_at > now()
RETURNING attempts;

-- name: DeleteLoginChallenge :execrows
DELETE FROM login_challenges WHERE id = $1;

-- name: DeleteUserLoginChallenges :execrows
DELETE FROM login_challenges WHERE user_id = $1 AND kind = $2;

-- name: SetUserTwoFAEmail :execrows
UPDATE users SET twofa_email_enabled = $2, updated_at = now() WHERE id = $1;

-- name: SetUserPasswordLoginDisabled :execrows
UPDATE users SET password_login_disabled = $2, updated_at = now() WHERE id = $1;
