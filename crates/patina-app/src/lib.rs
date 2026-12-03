//! Application services.
//!
//! Services orchestrate repositories, storage and authorization. Handlers call
//! services; authorization is enforced here, never in a handler
//! (`ARCHITECTURE.md` §3 and §4).

pub mod auth;
pub mod config;
pub mod error;
pub mod password;
pub mod state;

pub use auth::AuthService;
pub use config::{Config, DatabaseConfig};
pub use error::AppError;
pub use state::AppState;
