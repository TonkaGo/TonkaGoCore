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
