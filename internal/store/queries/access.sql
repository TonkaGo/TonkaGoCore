-- name: GetUserIsAdmin :one
SELECT is_admin FROM users WHERE id = $1 AND active = true;

-- name: ListUserPermissions :many
SELECT DISTINCT rp.permission
FROM user_roles ur JOIN role_permissions rp ON rp.role_id = ur.role_id
WHERE ur.user_id = $1;

-- name: ListUserWorkspaces :many
SELECT rw.role_id, rw.element_type, rw.path_prefix,
       rw.can_list, rw.can_view, rw.can_create, rw.can_save,
       rw.can_publish, rw.can_rename, rw.can_delete
FROM user_roles ur JOIN role_workspaces rw ON rw.role_id = ur.role_id
WHERE ur.user_id = $1
ORDER BY rw.role_id, rw.path_prefix;
