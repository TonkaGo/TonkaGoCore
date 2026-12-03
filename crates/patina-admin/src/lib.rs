//! Admin UI and admin API: Axum routing for `/admin` and `/admin/api/v1`
//! (`ARCHITECTURE.md` §14).

use std::fmt::Write as _;
use std::sync::Arc;

use argon2::password_hash::rand_core::{OsRng, RngCore};
use axum::extract::{Form, State};
use axum::http::StatusCode;
use axum::response::{Html, IntoResponse, Redirect, Response};
use axum::routing::{get, post};
use axum::Router;
use patina_app::{AppError, AppState};
use patina_render::TemplateEngine;
use serde::Deserialize;
use serde_json::json;
use time::Duration;
use tower_sessions::{cookie::Key, cookie::SameSite, Expiry, Session, SessionManagerLayer};

const SESSION_USER_ID: &str = "user_id";
const SESSION_CSRF: &str = "csrf_token";

/// State shared by admin handlers.
#[derive(Clone)]
pub struct AdminState {
    pub app: AppState,
    pub templates: Arc<TemplateEngine>,
}

/// Build the admin router (login, logout, dashboard) with session support.
pub fn router(state: AppState, templates: Arc<TemplateEngine>) -> Router {
    let key = Key::from(state.config.session_secret.as_bytes());
    let session_layer = SessionManagerLayer::new(state.session_store())
        .with_secure(state.config.cookie_secure)
        .with_same_site(SameSite::Lax)
        .with_http_only(true)
        .with_expiry(Expiry::OnInactivity(Duration::hours(8)))
        .with_signed(key);

    let admin_state = AdminState {
        app: state,
        templates,
    };

    Router::new()
        .route("/admin/login", get(login_form).post(login))
        .route("/admin/logout", post(logout))
        .route("/admin", get(dashboard))
        .layer(session_layer)
        .with_state(admin_state)
}

#[derive(Debug)]
struct AdminError(AppError);

impl From<AppError> for AdminError {
    fn from(error: AppError) -> Self {
        Self(error)
    }
}

impl IntoResponse for AdminError {
    fn into_response(self) -> Response {
        tracing::error!(error = %self.0, "admin request failed");
        (StatusCode::INTERNAL_SERVER_ERROR, "internal server error").into_response()
    }
}

fn session_error(error: impl std::fmt::Display) -> AdminError {
    AdminError(AppError::Session(error.to_string()))
}

fn render_error(error: patina_render::RenderError) -> AdminError {
    AdminError(AppError::Render(error.to_string()))
}

#[derive(Deserialize)]
struct LoginForm {
    username: String,
    password: String,
    csrf_token: String,
}

#[derive(Deserialize)]
struct LogoutForm {
    csrf_token: String,
}

async fn login_form(
    State(state): State<AdminState>,
    session: Session,
) -> Result<Response, AdminError> {
    if current_user_id(&session).await?.is_some() {
        return Ok(Redirect::to("/admin").into_response());
    }

    let csrf = csrf_token(&session).await?;
    let html = state
        .templates
        .render(
            "admin/login.html",
            &json!({ "csrf_token": csrf, "error": null, "username": "" }),
        )
        .map_err(render_error)?;
    Ok(Html(html).into_response())
}

async fn login(
    State(state): State<AdminState>,
    session: Session,
    Form(form): Form<LoginForm>,
) -> Result<Response, AdminError> {
    let expected = session
        .get::<String>(SESSION_CSRF)
        .await
        .map_err(session_error)?;
    if expected.as_deref() != Some(form.csrf_token.as_str()) {
        return Ok(StatusCode::FORBIDDEN.into_response());
    }

    match state.app.auth.login(&form.username, &form.password).await {
        Ok(user) => {
            session
                .insert(SESSION_USER_ID, user.id)
                .await
                .map_err(session_error)?;
            let csrf = random_token()?;
            session
                .insert(SESSION_CSRF, &csrf)
                .await
                .map_err(session_error)?;
            Ok(Redirect::to("/admin").into_response())
        }
        Err(AppError::InvalidCredentials | AppError::InactiveUser) => {
            let csrf = expected.unwrap_or_default();
            let html = state
                .templates
                .render(
                    "admin/login.html",
                    &json!({
                        "csrf_token": csrf,
                        "error": "Ungültige Zugangsdaten.",
                        "username": form.username,
                    }),
                )
                .map_err(render_error)?;
            Ok((StatusCode::UNAUTHORIZED, Html(html)).into_response())
        }
        Err(error) => Err(AdminError(error)),
    }
}

async fn logout(session: Session, Form(form): Form<LogoutForm>) -> Result<Response, AdminError> {
    let expected = session
        .get::<String>(SESSION_CSRF)
        .await
        .map_err(session_error)?;
    if expected.as_deref() != Some(form.csrf_token.as_str()) {
        return Ok(StatusCode::FORBIDDEN.into_response());
    }

    session.flush().await.map_err(session_error)?;
    Ok(Redirect::to("/admin/login").into_response())
}

async fn dashboard(
    State(state): State<AdminState>,
    session: Session,
) -> Result<Response, AdminError> {
    let Some(user_id) = current_user_id(&session).await? else {
        return Ok(Redirect::to("/admin/login").into_response());
    };

    let Some(user) = state.app.auth.find_user(user_id).await? else {
        session.flush().await.map_err(session_error)?;
        return Ok(Redirect::to("/admin/login").into_response());
    };

    let csrf = csrf_token(&session).await?;
    let html = state
        .templates
        .render(
            "admin/dashboard.html",
            &json!({
                "username": user.username,
                "display_name": user.display_name,
                "csrf_token": csrf,
            }),
        )
        .map_err(render_error)?;
    Ok(Html(html).into_response())
}

async fn current_user_id(session: &Session) -> Result<Option<i64>, AdminError> {
    session
        .get::<i64>(SESSION_USER_ID)
        .await
        .map_err(session_error)
}

async fn csrf_token(session: &Session) -> Result<String, AdminError> {
    if let Some(token) = session
        .get::<String>(SESSION_CSRF)
        .await
        .map_err(session_error)?
    {
        return Ok(token);
    }

    let token = random_token()?;
    session
        .insert(SESSION_CSRF, &token)
        .await
        .map_err(session_error)?;
    Ok(token)
}

fn random_token() -> Result<String, AdminError> {
    let mut bytes = [0u8; 32];
    OsRng.fill_bytes(&mut bytes);
    let mut token = String::with_capacity(bytes.len() * 2);
    for byte in bytes {
        write!(&mut token, "{byte:02x}")
            .map_err(|_| AdminError(AppError::Session("token formatting failed".to_owned())))?;
    }
    Ok(token)
}

#[cfg(test)]
mod tests {
    use std::path::{Path, PathBuf};

    use axum::body::Body;
    use axum::http::{Request, StatusCode};
    use patina_app::Config;
    use sqlx::PgPool;
    use tower::ServiceExt;

    use super::*;

    fn test_state(pool: PgPool) -> AppState {
        let config = Arc::new(Config {
            database_url: "postgres://unused".to_owned(),
            bind_addr: "127.0.0.1:0".to_owned(),
            max_connections: 1,
            session_secret: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
                .to_owned(),
            cookie_secure: false,
            data_dir: PathBuf::from("./data"),
            builtin_templates_dir: PathBuf::from("../../templates"),
            log_filter: "info".to_owned(),
        });
        AppState::new(config, pool)
    }

    fn test_router(state: AppState) -> Router {
        let templates = Arc::new(
            TemplateEngine::load(Path::new("../../templates"), Path::new("./does-not-exist"))
                .expect("templates load"),
        );
        router(state, templates)
    }

    fn extract_csrf(html: &str) -> String {
        let marker = "name=\"csrf_token\" value=\"";
        let start = html.find(marker).expect("csrf field") + marker.len();
        let end = html[start..].find('"').expect("closing quote") + start;
        html[start..end].to_owned()
    }

    fn cookie_from(response: &Response) -> Option<String> {
        response
            .headers()
            .get("set-cookie")
            .and_then(|value| value.to_str().ok())
            .and_then(|value| value.split(';').next())
            .map(str::to_owned)
    }

    #[sqlx::test(migrations = "../../migrations")]
    async fn unauthenticated_dashboard_redirects(
        pool: PgPool,
    ) -> Result<(), Box<dyn std::error::Error>> {
        let response = test_router(test_state(pool))
            .oneshot(Request::builder().uri("/admin").body(Body::empty())?)
            .await?;
        assert_eq!(response.status(), StatusCode::SEE_OTHER);
        assert_eq!(
            response
                .headers()
                .get("location")
                .and_then(|v| v.to_str().ok()),
            Some("/admin/login")
        );
        Ok(())
    }

    #[sqlx::test(migrations = "../../migrations")]
    async fn login_form_renders_csrf(pool: PgPool) -> Result<(), Box<dyn std::error::Error>> {
        let response = test_router(test_state(pool))
            .oneshot(Request::builder().uri("/admin/login").body(Body::empty())?)
            .await?;
        assert_eq!(response.status(), StatusCode::OK);

        let body = axum::body::to_bytes(response.into_body(), usize::MAX).await?;
        let html = String::from_utf8(body.to_vec())?;
        assert!(html.contains("name=\"csrf_token\""));
        Ok(())
    }

    #[sqlx::test(migrations = "../../migrations")]
    async fn login_rejects_bad_csrf(pool: PgPool) -> Result<(), Box<dyn std::error::Error>> {
        let response = test_router(test_state(pool))
            .oneshot(
                Request::builder()
                    .method("POST")
                    .uri("/admin/login")
                    .header("content-type", "application/x-www-form-urlencoded")
                    .body(Body::from(
                        "username=alice&password=secret&csrf_token=wrong",
                    ))?,
            )
            .await?;
        assert_eq!(response.status(), StatusCode::FORBIDDEN);
        Ok(())
    }

    #[sqlx::test(migrations = "../../migrations")]
    async fn full_login_flow_reaches_dashboard(
        pool: PgPool,
    ) -> Result<(), Box<dyn std::error::Error>> {
        let state = test_state(pool);
        state
            .auth
            .create_user(
                "alice",
                "alice@example.com",
                "s3cret-password",
                "Alice",
                false,
            )
            .await?;
        let app = test_router(state);

        let response = app
            .clone()
            .oneshot(Request::builder().uri("/admin/login").body(Body::empty())?)
            .await?;
        assert_eq!(response.status(), StatusCode::OK);
        let cookie = cookie_from(&response).expect("session cookie");
        let body = axum::body::to_bytes(response.into_body(), usize::MAX).await?;
        let html = String::from_utf8(body.to_vec())?;
        let csrf = extract_csrf(&html);

        let form = format!("username=alice&password=s3cret-password&csrf_token={csrf}");
        let response = app
            .clone()
            .oneshot(
                Request::builder()
                    .method("POST")
                    .uri("/admin/login")
                    .header("content-type", "application/x-www-form-urlencoded")
                    .header("cookie", cookie.as_str())
                    .body(Body::from(form))?,
            )
            .await?;
        assert_eq!(response.status(), StatusCode::SEE_OTHER);
        let cookie = cookie_from(&response).unwrap_or(cookie);

        let response = app
            .oneshot(
                Request::builder()
                    .uri("/admin")
                    .header("cookie", cookie.as_str())
                    .body(Body::empty())?,
            )
            .await?;
        assert_eq!(response.status(), StatusCode::OK);
        let body = axum::body::to_bytes(response.into_body(), usize::MAX).await?;
        let html = String::from_utf8(body.to_vec())?;
        assert!(html.contains("Alice"));
        Ok(())
    }
}
