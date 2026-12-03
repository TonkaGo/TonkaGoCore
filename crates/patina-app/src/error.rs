//! Application error type.

use patina_db::DbError;
use thiserror::Error;

/// Errors raised by application services.
#[derive(Debug, Error)]
pub enum AppError {
    #[error(transparent)]
    Db(#[from] DbError),

    /// Username or password was wrong (intentionally not more specific).
    #[error("invalid credentials")]
    InvalidCredentials,

    /// The account exists but is disabled.
    #[error("user is inactive")]
    InactiveUser,

    /// Password hashing or verification failed.
    #[error("password error: {0}")]
    Password(String),

    /// Configuration is missing or invalid.
    #[error("invalid configuration: {0}")]
    Config(String),

    /// Session handling failed.
    #[error("session error: {0}")]
    Session(String),

    /// Template rendering failed.
    #[error("render error: {0}")]
    Render(String),
}
