//! Database error type.

use thiserror::Error;

/// Errors raised by the database layer.
#[derive(Debug, Error)]
pub enum DbError {
    #[error(transparent)]
    Sqlx(#[from] sqlx::Error),

    #[error(transparent)]
    Migration(#[from] sqlx::migrate::MigrateError),

    /// A unique constraint was violated (for example a duplicate username).
    #[error("conflict: {0}")]
    Conflict(String),

    /// Stored data could not be mapped to a domain type.
    #[error("invalid data: {0}")]
    InvalidData(String),

    /// The requested row does not exist.
    #[error("not found")]
    NotFound,
}

/// Map a raw SQLx error, translating unique violations into [`DbError::Conflict`].
pub(crate) fn map_sqlx_error(error: sqlx::Error) -> DbError {
    if let sqlx::Error::Database(ref database_error) = error {
        if database_error.code().as_deref() == Some("23505") {
            return DbError::Conflict(database_error.message().to_owned());
        }
    }
    DbError::Sqlx(error)
}
