-- name: ConsumeFormRateLimit :one
INSERT INTO form_rate_limits (key, attempts, expires_at)
VALUES (sqlc.arg(key), 1, now() + make_interval(secs => sqlc.arg(window_seconds)::int))
ON CONFLICT (key) DO UPDATE SET
    attempts = CASE WHEN form_rate_limits.expires_at <= now() THEN 1
                    WHEN form_rate_limits.attempts >= sqlc.arg(max_attempts)::int
                    THEN sqlc.arg(max_attempts)::int + 1
                    ELSE form_rate_limits.attempts + 1 END,
    expires_at = CASE WHEN form_rate_limits.expires_at <= now()
                      THEN now() + make_interval(secs => sqlc.arg(window_seconds)::int)
                      ELSE form_rate_limits.expires_at END
RETURNING attempts, expires_at;

-- name: DeleteExpiredFormRateLimits :execrows
DELETE FROM form_rate_limits WHERE expires_at <= now();
