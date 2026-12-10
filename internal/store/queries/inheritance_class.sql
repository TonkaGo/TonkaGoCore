-- name: LockClassForInheritanceUpdate :one
SELECT * FROM object_classes WHERE id = $1 FOR UPDATE;

-- name: HasInheritedObjectsOfClass :one
SELECT EXISTS (
    SELECT 1 FROM objects WHERE class_id = $1 AND inherit_parent
)::boolean;
