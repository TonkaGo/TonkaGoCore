//! Permission model (`ARCHITECTURE.md` §5.1).
//!
//! Two kinds of permissions exist:
//!
//! * **Global permissions** (`role_permissions`), e.g. `users.manage`.
//! * **Workspace rights** (`role_workspaces`), scoped to an element type and a
//!   path prefix.
//!
//! Resolution rules:
//!
//! 1. `is_admin` allows everything.
//! 2. Global permissions are the union over all roles.
//! 3. Workspace rights: the **longest matching prefix wins per role**, and the
//!    rights of all roles are **unioned**.
//! 4. No matching grant means denied (default deny).

use std::collections::BTreeSet;

/// The kind of tree element a workspace grant applies to.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub enum ElementType {
    Document,
    Asset,
    Object,
}

impl ElementType {
    /// The stable database/API representation.
    pub const fn as_str(self) -> &'static str {
        match self {
            Self::Document => "document",
            Self::Asset => "asset",
            Self::Object => "object",
        }
    }

    /// Parse the database/API representation.
    pub fn parse(value: &str) -> Option<Self> {
        match value {
            "document" => Some(Self::Document),
            "asset" => Some(Self::Asset),
            "object" => Some(Self::Object),
            _ => None,
        }
    }
}

impl std::str::FromStr for ElementType {
    type Err = crate::error::CoreError;

    fn from_str(value: &str) -> Result<Self, Self::Err> {
        Self::parse(value)
            .ok_or_else(|| crate::error::CoreError::InvalidElementType(value.to_owned()))
    }
}

impl std::fmt::Display for ElementType {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.write_str(self.as_str())
    }
}

/// A single right within a workspace grant.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub enum PathRight {
    List,
    View,
    Create,
    Save,
    Publish,
    Rename,
    Delete,
}

/// The set of rights granted on a path.
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq)]
pub struct PathRights {
    pub list: bool,
    pub view: bool,
    pub create: bool,
    pub save: bool,
    pub publish: bool,
    pub rename: bool,
    pub delete: bool,
}

impl PathRights {
    /// No rights at all (used for default deny).
    pub const NONE: Self = Self {
        list: false,
        view: false,
        create: false,
        save: false,
        publish: false,
        rename: false,
        delete: false,
    };

    /// Every right (used for administrators).
    pub const ALL: Self = Self {
        list: true,
        view: true,
        create: true,
        save: true,
        publish: true,
        rename: true,
        delete: true,
    };

    /// Whether the given right is granted.
    pub const fn allows(self, right: PathRight) -> bool {
        match right {
            PathRight::List => self.list,
            PathRight::View => self.view,
            PathRight::Create => self.create,
            PathRight::Save => self.save,
            PathRight::Publish => self.publish,
            PathRight::Rename => self.rename,
            PathRight::Delete => self.delete,
        }
    }

    /// Union of two right sets (a right granted by either side applies).
    pub const fn union(self, other: Self) -> Self {
        Self {
            list: self.list || other.list,
            view: self.view || other.view,
            create: self.create || other.create,
            save: self.save || other.save,
            publish: self.publish || other.publish,
            rename: self.rename || other.rename,
            delete: self.delete || other.delete,
        }
    }
}

impl std::ops::BitOr for PathRights {
    type Output = Self;

    fn bitor(self, rhs: Self) -> Self::Output {
        self.union(rhs)
    }
}

/// One row of `role_workspaces` projected into the domain.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct WorkspaceGrant {
    pub role_id: i64,
    pub element_type: ElementType,
    pub path_prefix: String,
    pub rights: PathRights,
}

impl WorkspaceGrant {
    pub fn new(
        role_id: i64,
        element_type: ElementType,
        path_prefix: impl Into<String>,
        rights: PathRights,
    ) -> Self {
        Self {
            role_id,
            element_type,
            path_prefix: path_prefix.into(),
            rights,
        }
    }
}

/// Everything needed to answer authorization questions for one user.
#[derive(Debug, Clone, Default)]
pub struct UserAccess {
    pub is_admin: bool,
    pub global_permissions: BTreeSet<String>,
    pub workspaces: Vec<WorkspaceGrant>,
}

impl UserAccess {
    /// Whether a global permission (e.g. `users.manage`) is granted.
    pub fn has_permission(&self, permission: &str) -> bool {
        self.is_admin || self.global_permissions.contains(permission)
    }

    /// Resolved rights for an element type and path.
    pub fn rights_for(&self, element_type: ElementType, path: &str) -> PathRights {
        if self.is_admin {
            return PathRights::ALL;
        }
        resolve_path_rights(&self.workspaces, element_type, path)
    }

    /// Whether a specific right is granted for an element type and path.
    pub fn allows(&self, element_type: ElementType, path: &str, right: PathRight) -> bool {
        self.rights_for(element_type, path).allows(right)
    }
}

/// Normalize a path to start with `/` and have no trailing slash (except `/`).
fn normalize_path(path: &str) -> String {
    let mut normalized = String::with_capacity(path.len() + 1);
    if !path.starts_with('/') {
        normalized.push('/');
    }
    normalized.push_str(path);
    while normalized.len() > 1 && normalized.ends_with('/') {
        normalized.pop();
    }
    normalized
}

/// Whether `prefix` is a path-segment prefix of `path`.
///
/// `/news` matches `/news` and `/news/2026`, but not `/newsletter`.
fn path_matches_prefix(path: &str, prefix: &str) -> bool {
    let prefix = normalize_path(prefix);
    if prefix == "/" {
        return path.starts_with('/');
    }
    path == prefix
        || path
            .strip_prefix(&prefix)
            .is_some_and(|rest| rest.starts_with('/'))
}

/// Resolve workspace rights for a path (`ARCHITECTURE.md` §5.1).
///
/// The longest matching prefix wins per role; rights from different roles are
/// unioned. If no grant matches, the result is [`PathRights::NONE`].
pub fn resolve_path_rights(
    workspaces: &[WorkspaceGrant],
    element_type: ElementType,
    path: &str,
) -> PathRights {
    let path = normalize_path(path);

    // Per role: (role_id, matched prefix length, rights).
    let mut per_role: Vec<(i64, usize, PathRights)> = Vec::new();

    for grant in workspaces
        .iter()
        .filter(|grant| grant.element_type == element_type)
    {
        if !path_matches_prefix(&path, &grant.path_prefix) {
            continue;
        }
        let prefix_len = normalize_path(&grant.path_prefix).len();

        match per_role
            .iter_mut()
            .find(|(role_id, _, _)| *role_id == grant.role_id)
        {
            Some((_, best_len, best_rights)) => {
                if prefix_len > *best_len {
                    *best_len = prefix_len;
                    *best_rights = grant.rights;
                }
            }
            None => per_role.push((grant.role_id, prefix_len, grant.rights)),
        }
    }

    per_role
        .into_iter()
        .fold(PathRights::NONE, |rights, (_, _, grant_rights)| {
            rights.union(grant_rights)
        })
}

#[cfg(test)]
mod tests {
    use super::*;

    fn rights(list: bool, view: bool, create: bool, save: bool) -> PathRights {
        PathRights {
            list,
            view,
            create,
            save,
            publish: false,
            rename: false,
            delete: false,
        }
    }

    fn grant(role: i64, element: ElementType, prefix: &str, rights: PathRights) -> WorkspaceGrant {
        WorkspaceGrant::new(role, element, prefix, rights)
    }

    #[test]
    fn admin_allows_everything() {
        let access = UserAccess {
            is_admin: true,
            ..UserAccess::default()
        };
        assert!(access.has_permission("users.manage"));
        assert_eq!(
            access.rights_for(ElementType::Document, "/anything"),
            PathRights::ALL
        );
        assert!(access.allows(ElementType::Asset, "/deep/path", PathRight::Delete));
    }

    #[test]
    fn no_grant_means_default_deny() {
        let access = UserAccess::default();
        assert!(!access.has_permission("users.manage"));
        assert_eq!(
            access.rights_for(ElementType::Document, "/news"),
            PathRights::NONE
        );
    }

    #[test]
    fn global_permissions_are_independent_of_paths() {
        let mut access = UserAccess::default();
        access.global_permissions.insert("assets.upload".to_owned());
        assert!(access.has_permission("assets.upload"));
        assert!(!access.has_permission("users.manage"));
    }

    #[test]
    fn root_grant_applies_to_every_path() {
        let workspaces = vec![grant(
            1,
            ElementType::Document,
            "/",
            rights(true, true, false, false),
        )];
        assert!(resolve_path_rights(&workspaces, ElementType::Document, "/").list);
        assert!(resolve_path_rights(&workspaces, ElementType::Document, "/a/b").view);
    }

    #[test]
    fn longest_prefix_wins_per_role() {
        let workspaces = vec![
            grant(
                1,
                ElementType::Document,
                "/",
                rights(true, true, true, true),
            ),
            grant(
                1,
                ElementType::Document,
                "/news",
                rights(true, true, false, false),
            ),
        ];
        let resolved = resolve_path_rights(&workspaces, ElementType::Document, "/news/2026");
        assert!(resolved.view);
        assert!(!resolved.create);
        assert!(!resolved.save);
    }

    #[test]
    fn specific_prefix_can_revoke_within_a_role() {
        let workspaces = vec![
            grant(
                1,
                ElementType::Document,
                "/news",
                rights(true, true, true, true),
            ),
            grant(1, ElementType::Document, "/news/secret", PathRights::NONE),
        ];
        let resolved = resolve_path_rights(&workspaces, ElementType::Document, "/news/secret/x");
        assert_eq!(resolved, PathRights::NONE);
    }

    #[test]
    fn rights_are_unioned_across_roles() {
        let workspaces = vec![
            grant(
                1,
                ElementType::Document,
                "/news",
                rights(true, true, false, false),
            ),
            grant(
                2,
                ElementType::Document,
                "/news/2026",
                rights(false, false, true, true),
            ),
        ];
        let resolved = resolve_path_rights(&workspaces, ElementType::Document, "/news/2026/a");
        assert!(resolved.list);
        assert!(resolved.view);
        assert!(resolved.create);
        assert!(resolved.save);
    }

    #[test]
    fn prefix_must_respect_segment_boundaries() {
        let workspaces = vec![grant(1, ElementType::Document, "/news", PathRights::ALL)];
        assert_eq!(
            resolve_path_rights(&workspaces, ElementType::Document, "/newsletter"),
            PathRights::NONE
        );
        assert_eq!(
            resolve_path_rights(&workspaces, ElementType::Document, "/news/2026"),
            PathRights::ALL
        );
    }

    #[test]
    fn element_types_are_isolated() {
        let workspaces = vec![grant(1, ElementType::Asset, "/media", PathRights::ALL)];
        assert_eq!(
            resolve_path_rights(&workspaces, ElementType::Document, "/media"),
            PathRights::NONE
        );
        assert_eq!(
            resolve_path_rights(&workspaces, ElementType::Asset, "/media"),
            PathRights::ALL
        );
    }

    #[test]
    fn trailing_slashes_and_missing_leading_slash_are_normalized() {
        let workspaces = vec![grant(1, ElementType::Document, "/news/", PathRights::ALL)];
        assert_eq!(
            resolve_path_rights(&workspaces, ElementType::Document, "news/2026/"),
            PathRights::ALL
        );
    }

    #[test]
    fn element_type_parsing_roundtrip() {
        for element in [
            ElementType::Document,
            ElementType::Asset,
            ElementType::Object,
        ] {
            assert_eq!(ElementType::parse(element.as_str()), Some(element));
            assert_eq!(element.to_string(), element.as_str());
        }
        assert_eq!(ElementType::parse("unknown"), None);
        assert!("unknown".parse::<ElementType>().is_err());
    }
}
