use std::sync::Arc;

use anyhow::{bail, Context, Result};
use patina_app::{AppState, AuthService, Config, DatabaseConfig};
use patina_render::TemplateEngine;

#[tokio::main]
async fn main() -> Result<()> {
    let args: Vec<String> = std::env::args().skip(1).collect();
    let command = args.first().map(String::as_str).unwrap_or("help");

    match command {
        "version" | "--version" | "-V" => {
            println!("patina {}", env!("CARGO_PKG_VERSION"));
            Ok(())
        }
        "help" | "--help" | "-h" => {
            println!("{}", help_text());
            Ok(())
        }
        "serve" => serve().await,
        "migrate" => {
            if args.get(1).map(String::as_str) == Some("status") {
                migrate_status().await
            } else {
                migrate().await
            }
        }
        "user" => user_command(&args[1..]).await,
        "cache" if args.get(1).map(String::as_str) == Some("clear") => {
            println!("cache: nothing to clear yet");
            Ok(())
        }
        other => bail!("unknown command: {other}\n\n{}", help_text()),
    }
}

fn help_text() -> &'static str {
    "patina - self-hosted Rust CMS

Usage:
  patina serve
  patina migrate [status]
  patina version
  patina user create <username> <email> <display-name> [--admin]
  patina user reset-password <username>
  patina user list
  patina cache clear

Passwords are read from PATINA_USER_PASSWORD, never from arguments."
}

fn init_tracing(filter: &str) -> Result<()> {
    let env_filter =
        tracing_subscriber::EnvFilter::try_new(filter).context("invalid PATINA_LOG filter")?;
    let _ = tracing_subscriber::fmt()
        .with_env_filter(env_filter)
        .try_init();
    Ok(())
}

async fn connect_db() -> Result<(DatabaseConfig, sqlx::PgPool)> {
    let config = DatabaseConfig::from_env()?;
    let pool = patina_db::connect(&config.url, config.max_connections).await?;
    Ok((config, pool))
}

async fn migrate() -> Result<()> {
    let (_config, pool) = connect_db().await?;
    patina_db::migrations::run(&pool).await?;
    println!("migrations applied");
    Ok(())
}

async fn migrate_status() -> Result<()> {
    let (_config, pool) = connect_db().await?;
    let applied = patina_db::migrations::applied(&pool).await?;
    for migration in &applied {
        println!(
            "{:>4}  {:<6}  {}  {}",
            migration.version,
            if migration.success { "ok" } else { "failed" },
            migration.installed_on,
            migration.description
        );
    }
    println!(
        "applied: {}, pending: {}",
        applied.len(),
        patina_db::migrations::pending_count(&applied)
    );
    Ok(())
}

async fn serve() -> Result<()> {
    let config = Config::from_env()?;
    init_tracing(&config.log_filter)?;
    config
        .ensure_data_dirs()
        .context("creating data directories")?;

    let pool = patina_db::connect(&config.database_url, config.max_connections).await?;
    patina_db::migrations::run(&pool).await?;

    let templates = TemplateEngine::load(&config.builtin_templates_dir, &config.templates_dir())
        .context("loading templates")?;

    let state = AppState::new(Arc::new(config.clone()), pool);
    let app =
        patina_web::router(state.clone()).merge(patina_admin::router(state, Arc::new(templates)));

    let listener = tokio::net::TcpListener::bind(&config.bind_addr)
        .await
        .with_context(|| format!("binding {}", config.bind_addr))?;
    tracing::info!(addr = %config.bind_addr, "patina listening");

    axum::serve(listener, app).await.context("serving")?;
    Ok(())
}

async fn user_command(args: &[String]) -> Result<()> {
    let Some(subcommand) = args.first().map(String::as_str) else {
        bail!("usage: patina user create|reset-password|list ...");
    };
    let (_config, pool) = connect_db().await?;
    let auth = AuthService::new(pool.clone());

    match subcommand {
        "create" => {
            let username = args.get(1).context("username is required")?;
            let email = args.get(2).context("email is required")?;
            let display_name = args.get(3).context("display name is required")?;
            let is_admin = args.iter().any(|arg| arg == "--admin");
            let password = user_password()?;
            let user = auth
                .create_user(username, email, &password, display_name, is_admin)
                .await?;
            println!("created user {} (id {})", user.username, user.id);
        }
        "reset-password" => {
            let username = args.get(1).context("username is required")?;
            let password = user_password()?;
            auth.reset_password(username, &password).await?;
            println!("password updated for {username}");
        }
        "list" => {
            for user in patina_db::repositories::users::list(&pool).await? {
                println!("{}\t{}\t{}", user.id, user.username, user.email);
            }
        }
        other => bail!("unknown user subcommand: {other}"),
    }
    Ok(())
}

fn user_password() -> Result<String> {
    match std::env::var("PATINA_USER_PASSWORD") {
        Ok(password) if password.len() >= 8 => Ok(password),
        Ok(_) => bail!("PATINA_USER_PASSWORD must be at least 8 characters"),
        Err(_) => bail!("set PATINA_USER_PASSWORD (never pass passwords on the command line)"),
    }
}
