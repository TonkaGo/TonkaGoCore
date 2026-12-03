//! User repository.

use chrono::{DateTime, Utc};
use sqlx::PgPool;

use crate::error::{map_sqlx_error, DbError};

/// A user row mapped into the domain.
#[derive(Debug, Clone, sqlx::FromRow)]
pub struct User {
    pub id: i64,
    pub username: String,
    pub email: String,
    pub password_hash: String,
    pub display_name: String,
    pub language: String,
    pub is_admin: bool,
    pub active: bool,
    pub last_login_at: Option<DateTime<Utc>>,
    pub created_at: DateTime<Utc>,
    pub updated_at: DateTime<Utc>,
}

/// Fields required to create a user.
#[derive(Debug, Clone)]
pub struct NewUser<'a> {
    pub username: &'a str,
    pub email: &'a str,
    pub password_hash: &'a str,
    pub display_name: &'a str,
    pub is_admin: bool,
}

/// Create a user, returning the stored row.
pub async fn create(pool: &PgPool, new_user: &NewUser<'_>) -> Result<User, DbError> {
    sqlx::query_as::<_, User>(
        "INSERT INTO users (username, email, password_hash, display_name, is_admin) \
         VALUES ($1, $2, $3, $4, $5) \
         RETURNING id, username, email, password_hash, display_name, language, \
                   is_admin, active, last_login_at, created_at, updated_at",
    )
    .bind(new_user.username)
    .bind(new_user.email)
    .bind(new_user.password_hash)
    .bind(new_user.display_name)
    .bind(new_user.is_admin)
    .fetch_one(pool)
    .await
    .map_err(map_sqlx_error)
}

/// Find a user by primary key.
pub async fn find_by_id(pool: &PgPool, id: i64) -> Result<Option<User>, DbError> {
    sqlx::query_as::<_, User>(
        "SELECT id, username, email, password_hash, display_name, language, \
                is_admin, active, last_login_at, created_at, updated_at \
         FROM users WHERE id = $1",
    )
    .bind(id)
    .fetch_optional(pool)
    .await
    .map_err(map_sqlx_error)
}

/// Find a user by username.
pub async fn find_by_username(pool: &PgPool, username: &str) -> Result<Option<User>, DbError> {
    sqlx::query_as::<_, User>(
        "SELECT id, username, email, password_hash, display_name, language, \
                is_admin, active, last_login_at, created_at, updated_at \
         FROM users WHERE username = $1",
    )
    .bind(username)
    .fetch_optional(pool)
    .await
    .map_err(map_sqlx_error)
}

/// List all users ordered by username.
pub async fn list(pool: &PgPool) -> Result<Vec<User>, DbError> {
    sqlx::query_as::<_, User>(
        "SELECT id, username, email, password_hash, display_name, language, \
                is_admin, active, last_login_at, created_at, updated_at \
         FROM users ORDER BY username",
    )
    .fetch_all(pool)
    .await
    .map_err(map_sqlx_error)
}

/// Replace a user's password hash.
pub async fn update_password(pool: &PgPool, id: i64, password_hash: &str) -> Result<(), DbError> {
    let result =
        sqlx::query("UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1")
            .bind(id)
            .bind(password_hash)
            .execute(pool)
            .await
            .map_err(map_sqlx_error)?;

    if result.rows_affected() == 0 {
        return Err(DbError::NotFound);
    }
    Ok(())
}

/// Record a successful login.
pub async fn record_login(pool: &PgPool, id: i64) -> Result<(), DbError> {
    let result =
        sqlx::query("UPDATE users SET last_login_at = now(), updated_at = now() WHERE id = $1")
            .bind(id)
            .execute(pool)
            .await
            .map_err(map_sqlx_error)?;

    if result.rows_affected() == 0 {
        return Err(DbError::NotFound);
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    fn alice<'a>() -> NewUser<'a> {
        NewUser {
            username: "alice",
            email: "alice@example.com",
            password_hash: "argon2-placeholder",
            display_name: "Alice",
            is_admin: false,
        }
    }

    #[sqlx::test(migrations = "../../migrations")]
    async fn creates_and_finds_a_user(pool: PgPool) -> Result<(), DbError> {
        let created = create(&pool, &alice()).await?;
        assert_eq!(created.username, "alice");
        assert!(!created.is_admin);

        let found = find_by_username(&pool, "alice").await?;
        assert_eq!(found.map(|user| user.id), Some(created.id));

        let by_id = find_by_id(&pool, created.id).await?;
        assert_eq!(
            by_id.map(|user| user.email),
            Some("alice@example.com".to_owned())
        );
        Ok(())
    }

    #[sqlx::test(migrations = "../../migrations")]
    async fn duplicate_username_is_a_conflict(pool: PgPool) -> Result<(), DbError> {
        create(&pool, &alice()).await?;

        let mut duplicate = alice();
        duplicate.email = "other@example.com";
        let error = create(&pool, &duplicate)
            .await
            .expect_err("duplicate must fail");
        assert!(matches!(error, DbError::Conflict(_)));
        Ok(())
    }

    #[sqlx::test(migrations = "../../migrations")]
    async fn updates_password_and_records_login(pool: PgPool) -> Result<(), DbError> {
        let created = create(&pool, &alice()).await?;
        update_password(&pool, created.id, "new-hash").await?;
        record_login(&pool, created.id).await?;

        let stored = find_by_id(&pool, created.id).await?.expect("user exists");
        assert_eq!(stored.password_hash, "new-hash");
        assert!(stored.last_login_at.is_some());
        Ok(())
    }

    #[sqlx::test(migrations = "../../migrations")]
    async fn missing_user_is_not_found(pool: PgPool) -> Result<(), DbError> {
        assert!(find_by_id(&pool, 999).await?.is_none());
        assert!(matches!(
            update_password(&pool, 999, "hash").await,
            Err(DbError::NotFound)
        ));
        Ok(())
    }
}
