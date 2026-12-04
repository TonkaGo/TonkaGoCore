-- name: ListRoles :many
SELECT r.id, r.name, r.description,
       (SELECT count(*) FROM user_roles ur WHERE ur.role_id = r.id) AS user_count
FROM roles r ORDER BY r.name;

-- name: GetRole :one
SELECT r.id, r.name, r.description,
       (SELECT count(*) FROM user_roles ur WHERE ur.role_id = r.id) AS user_count
FROM roles r WHERE r.id = $1;

-- name: InsertRole :one
INSERT INTO roles (name, description) VALUES ($1, $2) RETURNING id, name, description;

-- name: UpdateRole :one
UPDATE roles SET name = $2, description = $3 WHERE id = $1 RETURNING id, name, description;

-- name: DeleteRole :execrows
DELETE FROM roles WHERE id = $1;

-- name: ListRolePermissions :many
SELECT permission FROM role_permissions WHERE role_id = $1 ORDER BY permission;

-- name: ReplaceRolePermissions :exec
DELETE FROM role_permissions WHERE role_id = $1;

-- name: InsertRolePermission :exec
INSERT INTO role_permissions (role_id, permission) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: ListRoleWorkspaces :many
SELECT role_id, element_type, path_prefix,
       can_list, can_view, can_create, can_save, can_publish, can_rename, can_delete
FROM role_workspaces WHERE role_id = $1 ORDER BY path_prefix;

-- name: InsertRoleWorkspace :one
INSERT INTO role_workspaces (role_id, element_type, path_prefix, can_list, can_view, can_create, can_save, can_publish, can_rename, can_delete)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id;

-- name: DeleteRoleWorkspaces :execrows
DELETE FROM role_workspaces WHERE role_id = $1;

-- name: AssignUserRole :exec
INSERT INTO user_roles (user_id, role_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: UnassignUserRole :execrows
DELETE FROM user_roles WHERE user_id = $1 AND role_id = $2;

-- name: ListUserRoles :many
SELECT r.id, r.name, r.description
FROM user_roles ur JOIN roles r ON r.id = ur.role_id
WHERE ur.user_id = $1 ORDER BY r.name;
