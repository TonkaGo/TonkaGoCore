package core

import (
	"fmt"
	"strings"
)

// ElementType is the kind of tree element a workspace grant applies to.
type ElementType string

const (
	ElementDocument ElementType = "document"
	ElementAsset    ElementType = "asset"
	ElementObject   ElementType = "object"
)

// ParseElementType parses the database/API representation.
func ParseElementType(value string) (ElementType, error) {
	switch value {
	case string(ElementDocument), string(ElementAsset), string(ElementObject):
		return ElementType(value), nil
	default:
		return "", fmt.Errorf("invalid element type: %s", value)
	}
}

// PathRight is a single right within a workspace grant.
type PathRight uint8

const (
	RightList PathRight = iota
	RightView
	RightCreate
	RightSave
	RightPublish
	RightRename
	RightDelete
)

// PathRights is the set of rights granted on a path.
type PathRights struct {
	List    bool `json:"list"`
	View    bool `json:"view"`
	Create  bool `json:"create"`
	Save    bool `json:"save"`
	Publish bool `json:"publish"`
	Rename  bool `json:"rename"`
	Delete  bool `json:"delete"`
}

// RightsNone grants nothing (default deny); RightsAll grants everything.
var (
	RightsNone = PathRights{}
	RightsAll  = PathRights{
		List:    true,
		View:    true,
		Create:  true,
		Save:    true,
		Publish: true,
		Rename:  true,
		Delete:  true,
	}
)

// Allows reports whether the given right is granted.
func (r PathRights) Allows(right PathRight) bool {
	switch right {
	case RightList:
		return r.List
	case RightView:
		return r.View
	case RightCreate:
		return r.Create
	case RightSave:
		return r.Save
	case RightPublish:
		return r.Publish
	case RightRename:
		return r.Rename
	case RightDelete:
		return r.Delete
	default:
		return false
	}
}

// Union returns the rights granted by either side.
func (r PathRights) Union(other PathRights) PathRights {
	return PathRights{
		List:    r.List || other.List,
		View:    r.View || other.View,
		Create:  r.Create || other.Create,
		Save:    r.Save || other.Save,
		Publish: r.Publish || other.Publish,
		Rename:  r.Rename || other.Rename,
		Delete:  r.Delete || other.Delete,
	}
}

// WorkspaceGrant is one row of role_workspaces projected into the domain.
type WorkspaceGrant struct {
	RoleID      int64       `json:"role_id"`
	ElementType ElementType `json:"element_type"`
	PathPrefix  string      `json:"path_prefix"`
	Rights      PathRights  `json:"rights"`
}

// UserAccess holds everything needed to answer authorization questions for
// one user.
type UserAccess struct {
	Sites *SitePolicy `json:"-"`
	// UserID identifies the user (audit fields like deleted_by).
	UserID            int64
	IsAdmin           bool
	GlobalPermissions map[string]bool
	Workspaces        []WorkspaceGrant
	// AllowedClasses is the class whitelist from the user's roles
	// (users.classes parity): an empty slice allows every
	// class, a non-empty one restricts object creation to the listed
	// class keys. Admins bypass it.
	AllowedClasses []string
}

// WithUserID returns a copy with the given user id (audit fields).
func (u UserAccess) WithUserID(userID int64) UserAccess {
	u.UserID = userID
	return u
}

// HasPermission reports whether a global permission (e.g. "users.manage")
// is granted.
func (u UserAccess) HasPermission(permission string) bool {
	// User administration and system settings affect the entire installation.
	if u.Sites != nil && (permission == "users.manage" || permission == "settings.manage") {
		return u.AllowsSite(permission, 0)
	}
	return u.IsAdmin || u.GlobalPermissions[permission]
}

// HasAllPermissions reports whether every listed global permission is
// granted (empty list means no restriction; admins pass always).
func (u UserAccess) HasAllPermissions(permissions []string) bool {
	if len(permissions) == 0 {
		return true
	}
	for _, permission := range permissions {
		if !u.HasPermission(permission) {
			return false
		}
	}
	return true
}

// HasAnyPermission reports whether at least one listed global
// permission is granted (empty list means no restriction; admins pass
// always).
func (u UserAccess) HasAnyPermission(permissions []string) bool {
	if len(permissions) == 0 || u.IsAdmin {
		return true
	}
	for _, permission := range permissions {
		if u.HasPermission(permission) {
			return true
		}
	}
	return false
}

// HasPermissionExpr checks a permission expression of a bundle
// declaration: one key, or alternatives separated by "|" of which one
// suffices (e.g. "ai.images|ai.manage"). Empty means no restriction.
func (u UserAccess) HasPermissionExpr(expr string) bool {
	return PermissionExprAllows(expr, u.HasPermission)
}

// PermissionExprAllows evaluates a permission expression (see
// HasPermissionExpr) against a lookup.
func PermissionExprAllows(expr string, has func(string) bool) bool {
	if strings.TrimSpace(expr) == "" {
		return true
	}
	for _, key := range strings.Split(expr, "|") {
		if key = strings.TrimSpace(key); key != "" && has(key) {
			return true
		}
	}
	return false
}

// RightsFor returns the resolved rights for an element type and path.
func (u UserAccess) RightsFor(elementType ElementType, path string) PathRights {
	if u.IsAdmin {
		return RightsAll
	}
	grants := u.Workspaces
	if elementType == ElementDocument && u.Sites != nil {
		site := u.Sites.Match(path)
		if !u.SiteMatches(site.ID) {
			return RightsNone
		}
		grants = make([]WorkspaceGrant, 0, len(u.Workspaces))
		for _, g := range u.Workspaces {
			if ids, limited := u.Sites.Roles[g.RoleID]; !limited || ids[site.ID] {
				grants = append(grants, g)
			}
		}
	}
	return ResolvePathRights(grants, elementType, path)
}

// Allows reports whether a specific right is granted for an element type
// and path.
func (u UserAccess) Allows(elementType ElementType, path string, right PathRight) bool {
	return u.RightsFor(elementType, path).Allows(right)
}

// normalizePath returns a path that starts with "/" and has no trailing
// slash (except "/"). Interior double slashes are kept unchanged; the
// matching stays segment-based.
func normalizePath(path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	for len(path) > 1 && strings.HasSuffix(path, "/") {
		path = path[:len(path)-1]
	}
	return path
}

// pathMatchesPrefix reports whether prefix is a path-segment prefix of
// path: "/news" matches "/news" and "/news/2026", but not "/newsletter".
func pathMatchesPrefix(path, prefix string) bool {
	prefix = normalizePath(prefix)
	if prefix == "/" {
		return strings.HasPrefix(path, "/")
	}
	if path == prefix {
		return true
	}
	rest, found := strings.CutPrefix(path, prefix)
	return found && strings.HasPrefix(rest, "/")
}

// ResolvePathRights resolves workspace rights for a path (ARCHITECTURE.md
// §5.1): the longest matching prefix wins per role; rights from different
// roles are unioned. No matching grant means RightsNone.
func ResolvePathRights(workspaces []WorkspaceGrant, elementType ElementType, path string) PathRights {
	path = normalizePath(path)

	type bestGrant struct {
		roleID int64
		length int
		rights PathRights
	}
	var perRole []bestGrant

	for _, grant := range workspaces {
		if grant.ElementType != elementType {
			continue
		}
		if !pathMatchesPrefix(path, grant.PathPrefix) {
			continue
		}
		prefixLen := len(normalizePath(grant.PathPrefix))

		found := false
		for i := range perRole {
			if perRole[i].roleID != grant.RoleID {
				continue
			}
			found = true
			if prefixLen > perRole[i].length {
				perRole[i].length = prefixLen
				perRole[i].rights = grant.Rights
			}
			break
		}
		if !found {
			perRole = append(perRole, bestGrant{grant.RoleID, prefixLen, grant.Rights})
		}
	}

	resolved := RightsNone
	for _, best := range perRole {
		resolved = resolved.Union(best.rights)
	}
	return resolved
}

// ObjectViewBoundaries evaluates each distinct workspace boundary once.
// Between boundaries the matching grants, including role overrides, are constant.
func (u UserAccess) ObjectViewBoundaries() map[string]bool {
	result := map[string]bool{"/": u.Allows(ElementObject, "/", RightView)}
	if !u.IsAdmin {
		for _, g := range u.Workspaces {
			if g.ElementType != ElementObject {
				continue
			}
			path := normalizePath(g.PathPrefix)
			result[path] = u.Allows(ElementObject, path, RightView)
		}
	}
	return result
}
