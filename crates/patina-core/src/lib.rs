//! Patina core: domain types, traits and pure business rules.
//!
//! This crate performs no I/O and has no dependency on SQLx, Axum or Tera
//! (see `ARCHITECTURE.md` §3).

pub mod error;
pub mod permission;

pub use error::CoreError;
pub use permission::{
    resolve_path_rights, ElementType, PathRight, PathRights, UserAccess, WorkspaceGrant,
};
