-- name: AppendEvent :exec
-- Take a snapshot of the most specific site during the existing insert.
-- Match whole path segments, including for a document just deleted.
INSERT INTO event_log (name, kind, element_id, path, user_id, source, origin, depth, security, data)
VALUES (sqlc.arg(name), sqlc.arg(kind), sqlc.arg(element_id), left(sqlc.arg(path)::text, 1000),
        sqlc.arg(user_id), sqlc.arg(source), sqlc.arg(origin), sqlc.arg(depth), sqlc.arg(security),
        CASE WHEN sqlc.arg(kind)::text = 'document' AND sqlc.arg(path)::text <> ''
        THEN sqlc.arg(payload)::jsonb || COALESCE((
            SELECT jsonb_build_object('site_key', s.key, 'site_id', s.id)
            FROM sites s JOIN documents d ON d.id = s.root_document_id
            WHERE d.path = sqlc.arg(path)::text
               OR starts_with(sqlc.arg(path)::text, rtrim(d.path, '/') || '/')
            ORDER BY length(d.path) DESC, s.id LIMIT 1
        ), '{}'::jsonb)
        ELSE sqlc.arg(payload)::jsonb END);

-- name: ListEventLog :many
-- Resolve current account names only for log reads, never on subscriber delivery.
SELECT e.*, COALESCE(u.username, '')::text AS username
FROM event_log e LEFT JOIN users u ON u.id = e.user_id
WHERE (sqlc.arg(include_security)::boolean OR NOT e.security)
  AND (sqlc.arg(event_name)::text = '' OR
       CASE WHEN sqlc.arg(is_prefix)::boolean THEN starts_with(e.name, sqlc.arg(event_name)::text)
            ELSE e.name = sqlc.arg(event_name)::text END)
  AND (sqlc.arg(kind)::text = '' OR e.kind = sqlc.arg(kind)::text)
  AND (sqlc.arg(element_id)::bigint <= 0 OR e.element_id = sqlc.arg(element_id)::bigint)
  AND (sqlc.arg(before_id)::bigint <= 0 OR e.id < sqlc.arg(before_id)::bigint)
  AND (sqlc.arg(actor)::text = '' OR lower(u.username) = lower(sqlc.arg(actor)::text)
       OR e.user_id::text = sqlc.arg(actor)::text)
  AND (sqlc.arg(bundle_key)::text = '' OR e.data->>'bundle' = sqlc.arg(bundle_key)::text)
  AND (sqlc.arg(site_key)::text = '' OR e.data->>'site_key' = sqlc.arg(site_key)::text)
  AND (sqlc.narg(since)::timestamptz IS NULL OR e.created_at >= sqlc.narg(since)::timestamptz)
  AND (sqlc.narg(until_time)::timestamptz IS NULL OR e.created_at < sqlc.narg(until_time)::timestamptz)
ORDER BY e.id DESC LIMIT sqlc.arg(page_size)::int;

-- name: EventBundleOrigins :many
-- Only read the facts needed for the same visibility checks as the event list.
SELECT DISTINCT (data->>'bundle')::text AS bundle_key,
  (CASE WHEN sqlc.arg(is_admin)::boolean THEN '' ELSE kind END)::text AS kind,
  (CASE WHEN sqlc.arg(is_admin)::boolean THEN '' ELSE path END)::text AS path,
  (CASE WHEN sqlc.arg(is_admin)::boolean THEN '{}'::jsonb ELSE
    jsonb_build_object('old_path',data->'old_path','site_id',data->'site_id') END)::jsonb AS visibility
FROM event_log
WHERE (sqlc.arg(is_admin)::boolean OR NOT security)
  AND jsonb_typeof(data->'bundle') = 'string' AND data->>'bundle' <> ''
ORDER BY bundle_key;
