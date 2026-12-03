//! Patina core: domain types, traits and pure business rules.
//!
//! This crate performs no I/O and has no dependency on SQLx, Axum or Tera
//! (see `ARCHITECTURE.md` §3).

pub mod error;
pub mod permission;
pub mod query;
pub mod schema;

pub use error::CoreError;
pub use permission::{
    resolve_path_rights, ElementType, PathRight, PathRights, UserAccess, WorkspaceGrant,
};
pub use query::{
    parse_filters, validate_field_path, FilterOp, FilterValue, ObjectFilter, ObjectQuery,
    ObjectQueryBuilder, OrderClause, QueryError, SortOrder, DEFAULT_LIMIT, MAX_LIMIT,
};
pub use schema::{
    validate_object_data, ClassDefinition, FieldDefinition, FieldType, SchemaError,
    ValidationErrors,
};
