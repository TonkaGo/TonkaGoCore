//! Database layer.
//!
//! Every SQL statement of the application lives in this crate; repositories
//! return domain types and perform no authorization checks
//! (`ARCHITECTURE.md` §3 and §4).

pub mod error;
pub mod migrations;
pub mod pool;
pub mod repositories;

pub use error::DbError;
pub use pool::{connect, connect_lazy, ping};
