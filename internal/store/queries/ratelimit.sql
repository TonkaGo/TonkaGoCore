-- name: GetLoginAttempt :one
SELECT failures, last_failure, locked_until FROM login_attempts WHERE key = $1;

-- name: UpsertLoginFailure :one
-- While locked, the counter freezes and the lock keeps its original
-- expiry (another failure must not unlock early).
INSERT INTO login_attempts (key, failures, last_failure, locked_until)
VALUES (sqlc.arg('key'), 1, now(), NULL)
ON CONFLICT (key) DO UPDATE SET
  failures = CASE
    WHEN login_attempts.locked_until IS NOT NULL AND login_attempts.locked_until > now() THEN login_attempts.failures
    WHEN login_attempts.last_failure < now() - interval '1 hour' THEN 1
    ELSE login_attempts.failures + 1 END,
  last_failure = now(),
  locked_until = CASE
    WHEN login_attempts.locked_until IS NOT NULL AND login_attempts.locked_until > now() THEN login_attempts.locked_until
    WHEN (CASE WHEN login_attempts.last_failure < now() - interval '1 hour' THEN 1 ELSE login_attempts.failures + 1 END) >= sqlc.arg('max_failures')::int THEN now() + make_interval(secs => sqlc.arg('lock_seconds')::int)
    ELSE NULL END
RETURNING failures, locked_until;

-- name: ClearLoginAttempts :execrows
DELETE FROM login_attempts WHERE key = $1;

-- name: DeleteExpiredLoginAttempts :execrows
DELETE FROM login_attempts
WHERE last_failure < now() - interval '1 hour'
  AND (locked_until IS NULL OR locked_until < now());
