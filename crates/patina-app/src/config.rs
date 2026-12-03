//! Configuration from environment variables (`ARCHITECTURE.md` §15).
//!
//! Code and mutable data are kept apart: the application (image) ships
//! read-only code and built-in templates, while everything a deployment may
//! change lives under `PATINA_DATA_DIR` (default `/data` in containers):
//! `storage/`, `templates/`, `static/` and `extensions/`.

use std::env;
use std::path::PathBuf;

use crate::error::AppError;

/// Runtime configuration.
#[derive(Debug, Clone)]
pub struct Config {
    pub database_url: String,
    pub bind_addr: String,
    pub max_connections: u32,
    pub session_secret: String,
    pub cookie_secure: bool,
    pub data_dir: PathBuf,
    pub builtin_templates_dir: PathBuf,
    pub log_filter: String,
}

/// Database connection settings.
///
/// Migrations and CLI commands only need these; the full [`Config`] (including
/// the session secret) is only required to serve HTTP.
#[derive(Debug, Clone)]
pub struct DatabaseConfig {
    pub url: String,
    pub max_connections: u32,
}

impl DatabaseConfig {
    /// Read database settings from `PATINA_DATABASE_URL` and
    /// `PATINA_DB_MAX_CONNECTIONS`.
    pub fn from_env() -> Result<Self, AppError> {
        Ok(Self {
            url: required("PATINA_DATABASE_URL")?,
            max_connections: parse_u32("PATINA_DB_MAX_CONNECTIONS", 10)?,
        })
    }
}

impl Config {
    /// Read configuration from `PATINA_*` environment variables.
    pub fn from_env() -> Result<Self, AppError> {
        let database = DatabaseConfig::from_env()?;
        let session_secret = required("PATINA_SESSION_SECRET")?;
        if session_secret.len() < 64 {
            return Err(AppError::Config(
                "PATINA_SESSION_SECRET must be at least 64 characters".to_owned(),
            ));
        }

        Ok(Self {
            database_url: database.url,
            bind_addr: optional("PATINA_BIND_ADDR", "0.0.0.0:8080"),
            max_connections: database.max_connections,
            session_secret,
            cookie_secure: parse_bool("PATINA_COOKIE_SECURE", true)?,
            data_dir: PathBuf::from(optional("PATINA_DATA_DIR", "./data")),
            builtin_templates_dir: PathBuf::from(optional(
                "PATINA_BUILTIN_TEMPLATES_DIR",
                "templates",
            )),
            log_filter: optional("PATINA_LOG", "info,patina=debug"),
        })
    }

    /// Directory for user-overridable templates (persistent volume).
    pub fn templates_dir(&self) -> PathBuf {
        self.data_dir.join("templates")
    }

    /// Directory for user static assets (persistent volume).
    pub fn static_dir(&self) -> PathBuf {
        self.data_dir.join("static")
    }

    /// Directory for uploaded files (persistent volume).
    pub fn storage_dir(&self) -> PathBuf {
        self.data_dir.join("storage")
    }

    /// Directory for extensions/plugins (persistent volume, post-v1).
    pub fn extensions_dir(&self) -> PathBuf {
        self.data_dir.join("extensions")
    }

    /// Create the mutable data directories if they do not exist yet.
    pub fn ensure_data_dirs(&self) -> std::io::Result<()> {
        for dir in [
            self.templates_dir(),
            self.static_dir(),
            self.storage_dir(),
            self.extensions_dir(),
        ] {
            std::fs::create_dir_all(dir)?;
        }
        Ok(())
    }
}

fn required(key: &str) -> Result<String, AppError> {
    env::var(key).map_err(|_| AppError::Config(format!("{key} is required")))
}

fn optional(key: &str, default: &str) -> String {
    env::var(key).unwrap_or_else(|_| default.to_owned())
}

fn parse_u32(key: &str, default: u32) -> Result<u32, AppError> {
    match env::var(key) {
        Ok(value) => value
            .parse::<u32>()
            .map_err(|_| AppError::Config(format!("{key} must be a positive integer"))),
        Err(_) => Ok(default),
    }
}

fn parse_bool(key: &str, default: bool) -> Result<bool, AppError> {
    match env::var(key) {
        Ok(value) => match value.to_ascii_lowercase().as_str() {
            "1" | "true" | "yes" | "on" => Ok(true),
            "0" | "false" | "no" | "off" => Ok(false),
            _ => Err(AppError::Config(format!("{key} must be a boolean"))),
        },
        Err(_) => Ok(default),
    }
}
