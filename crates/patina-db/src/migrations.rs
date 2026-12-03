//! Embedded, forward-only migrations.
//!
//! Migrations are compiled into the binary so a container image can migrate
//! itself (`patina migrate`) without shipping the `migrations/` folder. SQLx
//! takes a PostgreSQL advisory lock while applying them, which makes concurrent
//! migration jobs safe.

use chrono::{DateTime, Utc};
use sqlx::migrate::Migrator;
use sqlx::PgPool;

use crate::error::DbError;

/// Migrations embedded from the workspace `migrations/` directory.
pub static MIGRATOR: Migrator = sqlx::migrate!("../../migrations");

/// One row of the SQLx migration history.
#[derive(Debug, Clone, sqlx::FromRow)]
pub struct AppliedMigration {
    pub version: i64,
    pub description: String,
    pub installed_on: DateTime<Utc>,
    pub success: bool,
}

/// Apply all pending migrations.
pub async fn run(pool: &PgPool) -> Result<(), DbError> {
    MIGRATOR.run(pool).await?;
    Ok(())
}

/// Read the applied migration history (empty if the schema is untouched).
pub async fn applied(pool: &PgPool) -> Result<Vec<AppliedMigration>, DbError> {
    let exists: bool = sqlx::query_scalar("SELECT to_regclass('_sqlx_migrations') IS NOT NULL")
        .fetch_one(pool)
        .await?;
    if !exists {
        return Ok(Vec::new());
    }

    let rows = sqlx::query_as::<_, AppliedMigration>(
        "SELECT version, description, installed_on, success \
         FROM _sqlx_migrations ORDER BY version",
    )
    .fetch_all(pool)
    .await?;
    Ok(rows)
}

/// Number of embedded migrations that have not been applied yet.
pub fn pending_count(applied: &[AppliedMigration]) -> usize {
    MIGRATOR.migrations.len().saturating_sub(applied.len())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[sqlx::test(migrations = "../../migrations")]
    async fn migrations_are_applied(pool: PgPool) -> Result<(), DbError> {
        let applied = applied(&pool).await?;
        assert!(!applied.is_empty());
        assert!(applied.iter().all(|migration| migration.success));
        Ok(())
    }

    #[sqlx::test(migrations = "../../migrations")]
    async fn running_migrations_again_is_idempotent(pool: PgPool) -> Result<(), DbError> {
        run(&pool).await?;
        run(&pool).await?;
        Ok(())
    }
}
