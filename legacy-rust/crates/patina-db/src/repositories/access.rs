//! Loads the authorization data a user needs (`ARCHITECTURE.md` §5.1).

use std::collections::BTreeSet;

use patina_core::{ElementType, PathRights, UserAccess, WorkspaceGrant};
use sqlx::PgPool;

use crate::error::{map_sqlx_error, DbError};

#[derive(Debug, sqlx::FromRow)]
struct WorkspaceRow {
    role_id: i64,
    element_type: String,
    path_prefix: String,
    can_list: bool,
    can_view: bool,
    can_create: bool,
    can_save: bool,
    can_publish: bool,
    can_rename: bool,
    can_delete: bool,
}

/// Load global permissions and workspace grants for a user.
pub async fn load(pool: &PgPool, user_id: i64) -> Result<UserAccess, DbError> {
    let is_admin: Option<bool> = sqlx::query_scalar("SELECT is_admin FROM users WHERE id = $1")
        .bind(user_id)
        .fetch_optional(pool)
        .await
        .map_err(map_sqlx_error)?;
    let Some(is_admin) = is_admin else {
        return Err(DbError::NotFound);
    };

    let permissions: Vec<String> = sqlx::query_scalar(
        "SELECT DISTINCT rp.permission \
         FROM user_roles ur JOIN role_permissions rp ON rp.role_id = ur.role_id \
         WHERE ur.user_id = $1",
    )
    .bind(user_id)
    .fetch_all(pool)
    .await
    .map_err(map_sqlx_error)?;

    let rows: Vec<WorkspaceRow> = sqlx::query_as(
        "SELECT rw.role_id, rw.element_type, rw.path_prefix, \
                rw.can_list, rw.can_view, rw.can_create, rw.can_save, \
                rw.can_publish, rw.can_rename, rw.can_delete \
         FROM user_roles ur JOIN role_workspaces rw ON rw.role_id = ur.role_id \
         WHERE ur.user_id = $1 \
         ORDER BY rw.role_id, rw.path_prefix",
    )
    .bind(user_id)
    .fetch_all(pool)
    .await
    .map_err(map_sqlx_error)?;

    let mut workspaces = Vec::with_capacity(rows.len());
    for row in rows {
        let element_type = ElementType::parse(&row.element_type).ok_or_else(|| {
            DbError::InvalidData(format!("unknown element_type: {}", row.element_type))
        })?;
        workspaces.push(WorkspaceGrant {
            role_id: row.role_id,
            element_type,
            path_prefix: row.path_prefix,
            rights: PathRights {
                list: row.can_list,
                view: row.can_view,
                create: row.can_create,
                save: row.can_save,
                publish: row.can_publish,
                rename: row.can_rename,
                delete: row.can_delete,
            },
        });
    }

    Ok(UserAccess {
        is_admin,
        global_permissions: permissions.into_iter().collect::<BTreeSet<_>>(),
        workspaces,
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::repositories::users::{self, NewUser};
    use patina_core::PathRight;

    async fn create_user(pool: &PgPool) -> Result<i64, DbError> {
        let user = users::create(
            pool,
            &NewUser {
                username: "editor",
                email: "editor@example.com",
                password_hash: "hash",
                display_name: "Editor",
                is_admin: false,
            },
        )
        .await?;
        Ok(user.id)
    }

    #[sqlx::test(migrations = "../../migrations")]
    async fn combines_permissions_and_workspaces(pool: PgPool) -> Result<(), DbError> {
        let user_id = create_user(&pool).await?;
        let role_id: i64 =
            sqlx::query_scalar("INSERT INTO roles (name) VALUES ('editors') RETURNING id")
                .fetch_one(&pool)
                .await?;

        sqlx::query("INSERT INTO user_roles (user_id, role_id) VALUES ($1, $2)")
            .bind(user_id)
            .bind(role_id)
            .execute(&pool)
            .await?;
        sqlx::query(
            "INSERT INTO role_permissions (role_id, permission) VALUES ($1, 'assets.upload')",
        )
        .bind(role_id)
        .execute(&pool)
        .await?;
        sqlx::query(
            "INSERT INTO role_workspaces \
             (role_id, element_type, path_prefix, can_list, can_view) \
             VALUES ($1, 'document', '/news', TRUE, TRUE)",
        )
        .bind(role_id)
        .execute(&pool)
        .await?;

        let access = load(&pool, user_id).await?;
        assert!(!access.is_admin);
        assert!(access.has_permission("assets.upload"));
        assert!(!access.has_permission("users.manage"));
        assert!(access.allows(ElementType::Document, "/news/2026", PathRight::View));
        assert!(access.allows(ElementType::Document, "/news", PathRight::List));
        assert!(!access.allows(ElementType::Document, "/shop", PathRight::View));
        assert!(!access.allows(ElementType::Asset, "/news", PathRight::View));
        Ok(())
    }

    #[sqlx::test(migrations = "../../migrations")]
    async fn admin_flag_is_loaded(pool: PgPool) -> Result<(), DbError> {
        let user = users::create(
            &pool,
            &NewUser {
                username: "root",
                email: "root@example.com",
                password_hash: "hash",
                display_name: "Root",
                is_admin: true,
            },
        )
        .await?;

        let access = load(&pool, user.id).await?;
        assert!(access.is_admin);
        assert!(access.allows(ElementType::Document, "/anything", PathRight::Delete));
        Ok(())
    }

    #[sqlx::test(migrations = "../../migrations")]
    async fn unknown_user_is_not_found(pool: PgPool) -> Result<(), DbError> {
        assert!(matches!(load(&pool, 999).await, Err(DbError::NotFound)));
        Ok(())
    }
}
