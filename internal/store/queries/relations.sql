-- name: DeleteRelationsForSource :execrows
DELETE FROM relations
WHERE source_type = $1 AND source_id = $2;

-- name: InsertRelation :exec
INSERT INTO relations (source_type, source_id, field_name, target_type, target_id, position)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListRelationsForSource :many
SELECT source_type, source_id, field_name, target_type, target_id, position
FROM relations
WHERE source_type = $1 AND source_id = $2
ORDER BY field_name, position, target_id;

-- name: ListRelationsForTarget :many
SELECT source_type, source_id, field_name, target_type, target_id, position
FROM relations
WHERE target_type = $1 AND target_id = $2
ORDER BY source_type, source_id, field_name, position;
