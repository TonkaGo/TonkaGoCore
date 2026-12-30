-- name: RecordError :exec
INSERT INTO error_log (day, fingerprint, level, message, source, details, count, first_seen, last_seen)
VALUES (sqlc.arg(day), sqlc.arg(fingerprint), sqlc.arg(level), sqlc.arg(message), sqlc.arg(source),
        sqlc.arg(details)::jsonb, sqlc.arg(count), sqlc.arg(first_seen), sqlc.arg(last_seen))
ON CONFLICT (day, fingerprint) DO UPDATE SET
  count = error_log.count + EXCLUDED.count,
  details = CASE WHEN EXCLUDED.last_seen >= error_log.last_seen THEN EXCLUDED.details ELSE error_log.details END,
  first_seen = LEAST(error_log.first_seen, EXCLUDED.first_seen),
  last_seen = GREATEST(error_log.last_seen, EXCLUDED.last_seen);

-- name: ErrorLogBundles :many
SELECT DISTINCT (details->>'bundle')::text AS bundle_key
FROM error_log WHERE coalesce(details->>'bundle','') <> ''
ORDER BY bundle_key;

-- name: ListErrorLog :many
SELECT * FROM error_log
WHERE (sqlc.arg(level)::text = '' OR level = sqlc.arg(level)::text)
  AND (sqlc.arg(origin)::text = '' OR
       (sqlc.arg(origin)::text = 'system' AND coalesce(details->>'bundle','') = '') OR
       ('bundle:' || (details->>'bundle')) = sqlc.arg(origin)::text)
  AND (sqlc.arg(search)::text = '' OR
       strpos(lower(concat_ws(' ', message, source, details::text)), lower(sqlc.arg(search)::text)) > 0)
  AND (sqlc.narg(since)::timestamptz IS NULL OR last_seen >= sqlc.narg(since)::timestamptz)
  AND (sqlc.narg(until_time)::timestamptz IS NULL OR first_seen < sqlc.narg(until_time)::timestamptz)
  AND (sqlc.narg(before_time)::timestamptz IS NULL OR
       (last_seen, id) < (sqlc.narg(before_time)::timestamptz, sqlc.arg(before_id)::bigint))
ORDER BY last_seen DESC, id DESC LIMIT sqlc.arg(page_size)::int;

-- name: PruneErrorLog :exec
-- Keep the retention period and never more than the newest rows.
DELETE FROM error_log
WHERE last_seen < sqlc.arg(oldest)::timestamptz
   OR id IN (SELECT e.id FROM error_log e ORDER BY e.last_seen DESC, e.id DESC OFFSET sqlc.arg(max_rows)::int);
