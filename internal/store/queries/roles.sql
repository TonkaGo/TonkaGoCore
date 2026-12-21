-- name: ListRoles :many
SELECT r.id, r.name, r.description, r.allowed_classes, count(ur.user_id) AS user_count
FROM roles r
LEFT JOIN user_roles ur ON ur.role_id = r.id
GROUP BY r.id, r.name, r.description, r.allowed_classes
ORDER BY r.name;

-- name: GetRole :one
SELECT r.id, r.name, r.description, r.allowed_classes, count(ur.user_id) AS user_count
FROM roles r
LEFT JOIN user_roles ur ON ur.role_id = r.id
WHERE r.id = $1
GROUP BY r.id, r.name, r.description, r.allowed_classes;

-- name: InsertRole :one
INSERT INTO roles (name, description, allowed_classes)
VALUES ($1, $2, $3)
RETURNING *;

-- name: UpdateRole :one
UPDATE roles SET name = $2, description = $3, allowed_classes = $4
WHERE id = $1
RETURNING *;

-- name: DeleteRole :execrows
DELETE FROM roles WHERE id = $1;

-- name: ListRolePermissions :many
SELECT permission FROM role_permissions WHERE role_id = $1 ORDER BY permission;

-- name: ReplaceRolePermissions :exec
WITH removed AS (
  DELETE FROM role_permissions
  WHERE role_id = $1 AND NOT (permission = ANY(sqlc.arg(keys)::text[]))
)
INSERT INTO role_permissions (role_id, permission)
SELECT $1, unnest(sqlc.arg(keys)::text[])
ON CONFLICT DO NOTHING;

-- name: InsertRolePermission :exec
INSERT INTO role_permissions (role_id, permission) VALUES ($1, $2);

-- name: ListRoleWorkspaces :many
SELECT * FROM role_workspaces WHERE role_id = $1 ORDER BY element_type, path_prefix;

-- name: InsertRoleWorkspace :one
INSERT INTO role_workspaces
  (role_id, element_type, path_prefix, can_list, can_view, can_create, can_save, can_publish, can_rename, can_delete)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: DeleteRoleWorkspaces :execrows
DELETE FROM role_workspaces WHERE role_id = $1;

-- name: AssignUserRole :exec
INSERT INTO user_roles (user_id, role_id) VALUES ($1, $2);

-- name: UnassignUserRole :execrows
DELETE FROM user_roles WHERE user_id = $1 AND role_id = $2;

-- name: ListUserRoles :many
SELECT r.id, r.name, r.description FROM roles r
JOIN user_roles ur ON ur.role_id = r.id
WHERE ur.user_id = $1
ORDER BY r.name;

-- name: ListUserAllowedClasses :many
SELECT DISTINCT c.class_name FROM (
  SELECT unnest(allowed_classes) AS class_name FROM roles r
  JOIN user_roles ur ON ur.role_id = r.id
  WHERE ur.user_id = $1 AND array_length(allowed_classes, 1) > 0
) c
WHERE NOT EXISTS (
  SELECT 1 FROM roles r2
  JOIN user_roles ur2 ON ur2.role_id = r2.id
  WHERE ur2.user_id = $1 AND array_length(r2.allowed_classes, 1) = 0
);
