//! Error type for the core domain.

use thiserror::Error;

/// Errors raised by pure core logic.
#[derive(Debug, Error, PartialEq, Eq)]
pub enum CoreError {
    /// A database/API string did not name a known element type.
    #[error("invalid element type: {0}")]
    InvalidElementType(String),

    /// A path was malformed (for example, did not start with `/`).
    #[error("invalid path: {0}")]
    InvalidPath(String),
}
