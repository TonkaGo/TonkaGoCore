//! Tera template engine with a built-in / user-override split.
//!
//! Built-in templates ship inside the image. A deployment can override any of
//! them by placing a file with the same relative name under
//! `PATINA_DATA_DIR/templates`; those files are never touched by an update.

use std::collections::BTreeMap;
use std::fs;
use std::path::Path;

use serde_json::Value;
use tera::Tera;
use thiserror::Error;

/// Errors raised while loading or rendering templates.
#[derive(Debug, Error)]
pub enum RenderError {
    #[error("template directory error: {0}")]
    Io(#[from] std::io::Error),

    #[error("template error: {0}")]
    Tera(#[from] tera::Error),
}

/// A loaded set of templates.
#[derive(Debug, Clone)]
pub struct TemplateEngine {
    tera: Tera,
}

impl TemplateEngine {
    /// Load built-in templates first, then apply user overrides by name.
    pub fn load(builtin_dir: &Path, user_dir: &Path) -> Result<Self, RenderError> {
        let mut templates = BTreeMap::new();
        collect_templates(builtin_dir, builtin_dir, &mut templates)?;
        if user_dir.is_dir() {
            collect_templates(user_dir, user_dir, &mut templates)?;
        }

        let mut tera = Tera::default();
        for (name, source) in templates {
            tera.add_raw_template(&name, &source)?;
        }
        Ok(Self { tera })
    }

    /// Render a template with a JSON context.
    pub fn render(&self, name: &str, context: &Value) -> Result<String, RenderError> {
        let context = tera::Context::from_serialize(context)?;
        Ok(self.tera.render(name, &context)?)
    }
}

fn collect_templates(
    root: &Path,
    dir: &Path,
    out: &mut BTreeMap<String, String>,
) -> Result<(), RenderError> {
    if !dir.is_dir() {
        return Ok(());
    }
    for entry in fs::read_dir(dir)? {
        let path = entry?.path();
        if path.is_dir() {
            collect_templates(root, &path, out)?;
        } else if path.extension().and_then(|extension| extension.to_str()) == Some("html") {
            let name = template_name(root, &path)?;
            out.insert(name, fs::read_to_string(&path)?);
        }
    }
    Ok(())
}

fn template_name(root: &Path, path: &Path) -> Result<String, RenderError> {
    let relative = path.strip_prefix(root).map_err(|_| {
        RenderError::Io(std::io::Error::new(
            std::io::ErrorKind::InvalidInput,
            "template is outside its root directory",
        ))
    })?;
    Ok(relative.to_string_lossy().replace('\\', "/"))
}

#[cfg(test)]
mod tests {
    use std::path::PathBuf;

    use super::*;

    fn temp_root(name: &str) -> PathBuf {
        let dir = std::env::temp_dir().join(format!("patina-render-{}-{name}", std::process::id()));
        let _ = fs::remove_dir_all(&dir);
        fs::create_dir_all(&dir).expect("create temp dir");
        dir
    }

    #[test]
    fn user_templates_override_builtin() {
        let root = temp_root("override");
        let builtin = root.join("builtin");
        let user = root.join("user");
        fs::create_dir_all(builtin.join("admin")).expect("builtin dir");
        fs::create_dir_all(user.join("admin")).expect("user dir");
        fs::write(builtin.join("admin/login.html"), "builtin {{ name }}").expect("write builtin");
        fs::write(user.join("admin/login.html"), "user {{ name }}").expect("write user");

        let engine = TemplateEngine::load(&builtin, &user).expect("load templates");
        let rendered = engine
            .render("admin/login.html", &serde_json::json!({ "name": "x" }))
            .expect("render");
        assert_eq!(rendered, "user x");

        let _ = fs::remove_dir_all(&root);
    }

    #[test]
    fn missing_user_directory_is_allowed() {
        let root = temp_root("missing-user");
        let builtin = root.join("builtin");
        fs::create_dir_all(&builtin).expect("builtin dir");
        fs::write(builtin.join("page.html"), "hello").expect("write");

        let engine =
            TemplateEngine::load(&builtin, &root.join("does-not-exist")).expect("load templates");
        assert_eq!(
            engine
                .render("page.html", &serde_json::json!({}))
                .expect("render"),
            "hello"
        );

        let _ = fs::remove_dir_all(&root);
    }
}
