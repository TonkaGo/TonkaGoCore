//! Shared application state.

use std::sync::Arc;

use patina_db::DbError;
use sqlx::PgPool;
use tower_sessions_sqlx_store::PostgresStore;

use crate::auth::AuthService;
use crate::config::Config;

/// Services and resources reachable from every handler.
#[derive(Clone)]
pub struct AppState {
    pub config: Arc<Config>,
    pub pool: PgPool,
    pub auth: AuthService,
}

impl AppState {
    pub fn new(config: Arc<Config>, pool: PgPool) -> Self {
        Self {
            config,
            auth: AuthService::new(pool.clone()),
            pool,
        }
    }

    /// PostgreSQL-backed session store (`tower_sessions::SessionStore`).
    pub fn session_store(&self) -> PostgresStore {
        PostgresStore::new(self.pool.clone())
    }

    /// Readiness check: is the database reachable?
    pub async fn is_ready(&self) -> Result<(), DbError> {
        patina_db::ping(&self.pool).await
    }
}
