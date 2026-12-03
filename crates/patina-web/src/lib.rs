//! Public frontend: Axum routing and delivery of rendered documents
//! (`ARCHITECTURE.md` §12, §14).

use axum::extract::State;
use axum::http::StatusCode;
use axum::response::IntoResponse;
use axum::routing::get;
use axum::Router;
use patina_app::AppState;

/// Health and readiness routes.
pub fn router(state: AppState) -> Router {
    Router::new()
        .route("/healthz", get(healthz))
        .route("/readyz", get(readyz))
        .with_state(state)
}

async fn healthz() -> impl IntoResponse {
    (StatusCode::OK, "ok")
}

async fn readyz(State(state): State<AppState>) -> impl IntoResponse {
    match state.is_ready().await {
        Ok(()) => (StatusCode::OK, "ready"),
        Err(error) => {
            tracing::warn!(%error, "readiness check failed");
            (StatusCode::SERVICE_UNAVAILABLE, "not ready")
        }
    }
}

#[cfg(test)]
mod tests {
    use std::path::PathBuf;
    use std::sync::Arc;

    use axum::body::Body;
    use axum::http::{Request, StatusCode};
    use patina_app::Config;
    use tower::ServiceExt;

    use super::*;

    fn test_state() -> AppState {
        let config = Arc::new(Config {
            database_url: "postgres://patina:patina@localhost/patina".to_owned(),
            bind_addr: "127.0.0.1:0".to_owned(),
            max_connections: 1,
            session_secret: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
                .to_owned(),
            cookie_secure: false,
            data_dir: PathBuf::from("./data"),
            builtin_templates_dir: PathBuf::from("templates"),
            log_filter: "info".to_owned(),
        });
        let pool = patina_db::connect_lazy(&config.database_url).expect("lazy pool");
        AppState::new(config, pool)
    }

    #[tokio::test]
    async fn healthz_returns_ok() {
        let response = router(test_state())
            .oneshot(
                Request::builder()
                    .uri("/healthz")
                    .body(Body::empty())
                    .expect("request"),
            )
            .await
            .expect("response");
        assert_eq!(response.status(), StatusCode::OK);
    }
}
