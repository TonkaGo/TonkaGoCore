-- name: DeleteRelationsForSource :execrows
DELETE FROM relations
WHERE source_type = $1 AND source_id = $2;

-- name: InsertRelation :exec
INSERT INTO relations (source_type, source_id, field_name, target_type, target_id, position)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: DeleteObjectLiveRelations :exec
DELETE FROM object_live_relations WHERE source_id = $1;

-- name: InsertObjectLiveRelation :exec
INSERT INTO object_live_relations (source_id, field_name, target_type, target_id, position)
VALUES ($1, $2, $3, $4, $5);

-- name: CopyObjectLiveRelationsToWorking :exec
INSERT INTO relations (source_type, source_id, field_name, target_type, target_id, position)
SELECT 'object', live.source_id, live.field_name, live.target_type, live.target_id, live.position
FROM object_live_relations live WHERE live.source_id = $1;

-- name: HasInheritedObjectChildren :one
SELECT EXISTS (SELECT 1 FROM objects WHERE parent_id = $1 AND inherit_parent)::boolean;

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
