//! Authentication and user services.

use patina_core::UserAccess;
use patina_db::repositories::access;
use patina_db::repositories::users::{self, NewUser, User};
use sqlx::PgPool;

use crate::error::AppError;
use crate::password;

/// Authentication and user management.
#[derive(Clone, Debug)]
pub struct AuthService {
    pool: PgPool,
}

impl AuthService {
    pub fn new(pool: PgPool) -> Self {
        Self { pool }
    }

    /// Verify credentials, reject inactive users, and record the login.
    pub async fn login(&self, username: &str, password: &str) -> Result<User, AppError> {
        let user = users::find_by_username(&self.pool, username).await?;
        let Some(user) = user else {
            return Err(AppError::InvalidCredentials);
        };
        if !user.active {
            return Err(AppError::InactiveUser);
        }
        if !password::verify_password(password, &user.password_hash)? {
            return Err(AppError::InvalidCredentials);
        }
        users::record_login(&self.pool, user.id).await?;
        Ok(user)
    }

    /// Create a user with a hashed password.
    pub async fn create_user(
        &self,
        username: &str,
        email: &str,
        password: &str,
        display_name: &str,
        is_admin: bool,
    ) -> Result<User, AppError> {
        let password_hash = password::hash_password(password)?;
        let user = users::create(
            &self.pool,
            &NewUser {
                username,
                email,
                password_hash: &password_hash,
                display_name,
                is_admin,
            },
        )
        .await?;
        Ok(user)
    }

    /// Set a new password for an existing user.
    pub async fn reset_password(&self, username: &str, new_password: &str) -> Result<(), AppError> {
        let user = users::find_by_username(&self.pool, username)
            .await?
            .ok_or(patina_db::DbError::NotFound)?;
        let password_hash = password::hash_password(new_password)?;
        users::update_password(&self.pool, user.id, &password_hash).await?;
        Ok(())
    }

    /// Look up a user by id.
    pub async fn find_user(&self, id: i64) -> Result<Option<User>, AppError> {
        Ok(users::find_by_id(&self.pool, id).await?)
    }

    /// Load global permissions and workspace grants for a user.
    pub async fn access(&self, user_id: i64) -> Result<UserAccess, AppError> {
        Ok(access::load(&self.pool, user_id).await?)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[sqlx::test(migrations = "../../migrations")]
    async fn login_succeeds_and_records_login(pool: PgPool) -> Result<(), AppError> {
        let auth = AuthService::new(pool.clone());
        let user = auth
            .create_user(
                "alice",
                "alice@example.com",
                "s3cret-password",
                "Alice",
                false,
            )
            .await?;

        let logged_in = auth.login("alice", "s3cret-password").await?;
        assert_eq!(logged_in.id, user.id);

        let refreshed = auth.find_user(user.id).await?.expect("user exists");
        assert!(refreshed.last_login_at.is_some());
        Ok(())
    }

    #[sqlx::test(migrations = "../../migrations")]
    async fn wrong_password_is_rejected(pool: PgPool) -> Result<(), AppError> {
        let auth = AuthService::new(pool);
        auth.create_user("bob", "bob@example.com", "right-password", "Bob", false)
            .await?;

        assert!(matches!(
            auth.login("bob", "wrong-password").await,
            Err(AppError::InvalidCredentials)
        ));
        assert!(matches!(
            auth.login("nobody", "whatever").await,
            Err(AppError::InvalidCredentials)
        ));
        Ok(())
    }

    #[sqlx::test(migrations = "../../migrations")]
    async fn inactive_user_cannot_log_in(pool: PgPool) -> Result<(), AppError> {
        let auth = AuthService::new(pool.clone());
        let user = auth
            .create_user("carol", "carol@example.com", "password", "Carol", false)
            .await?;
        sqlx::query("UPDATE users SET active = FALSE WHERE id = $1")
            .bind(user.id)
            .execute(&pool)
            .await
            .expect("update works");

        assert!(matches!(
            auth.login("carol", "password").await,
            Err(AppError::InactiveUser)
        ));
        Ok(())
    }

    #[sqlx::test(migrations = "../../migrations")]
    async fn reset_password_changes_credentials(pool: PgPool) -> Result<(), AppError> {
        let auth = AuthService::new(pool);
        auth.create_user("dave", "dave@example.com", "old-password", "Dave", false)
            .await?;
        auth.reset_password("dave", "new-password").await?;

        assert!(auth.login("dave", "new-password").await.is_ok());
        assert!(matches!(
            auth.login("dave", "old-password").await,
            Err(AppError::InvalidCredentials)
        ));
        Ok(())
    }
}
