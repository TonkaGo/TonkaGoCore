// Package bundleaccess holds the caller identity the core hands to
// bundles (bundle.Access is an alias of Access). The fields are
// unexported and the constructors live in this internal package, so a
// bundle in another module cannot build an Access itself: it receives
// one from the host (AccessFromRequest, UserAccess, SystemAccess).
// Before, bundle.Access was a plain struct and a bundle could simply
// claim IsAdmin: true for any user-triggered call.
package bundleaccess

import (
	"context"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// Access is the opaque caller identity of a bundle host call. The zero
// value grants nothing (reads see nothing, writes are refused).
type Access struct {
	themeSite string
	user      core.UserAccess
	system    string
	valid     bool
}

// FromUser wraps the resolved rights of a studio user (roles,
// workspaces, class whitelist).
func FromUser(user core.UserAccess) Access {
	return Access{user: user, valid: true}
}

// System is the explicit system identity (admin rights, mutations
// attributed to no user). reason is logged with every system write.
func System(reason string) Access {
	if reason == "" {
		reason = "unspecified"
	}
	return Access{user: core.UserAccess{IsAdmin: true}, system: reason, valid: true}
}

// Core returns the core rights of an access (host side only: the
// package is internal, bundles cannot import it).
func Core(access Access) core.UserAccess {
	if !access.valid {
		return core.UserAccess{}
	}
	return access.user
}

// UserID is the acting user (0 for system access and the zero value).
func (a Access) UserID() int64 {
	if a.system != "" {
		return 0
	}
	return a.user.UserID
}

// IsAdmin reports admin rights (system access is admin).
func (a Access) IsAdmin() bool { return a.valid && a.user.IsAdmin }

// IsSystem reports an explicit system access.
func (a Access) IsSystem() bool { return a.valid && a.system != "" }

// Reason is the logged purpose of a system access ("" for users).
func (a Access) Reason() string { return a.system }

// Valid reports whether the access came from the host (false for the
// zero value).
func (a Access) Valid() bool { return a.valid }

// Has reports whether a global permission (e.g. "ai.manage") is
// granted.
func (a Access) Has(permission string) bool {
	return a.valid && a.user.HasPermission(permission)
}

type requestKey struct{}

// WithRequest stores the access of an authenticated admin request (set
// by the plugin guard before the bundle handler runs).
func WithRequest(ctx context.Context, access Access) context.Context {
	return context.WithValue(ctx, requestKey{}, access)
}

// FromRequest returns the access stored by WithRequest.
func FromRequest(ctx context.Context) (Access, bool) {
	access, ok := ctx.Value(requestKey{}).(Access)
	return access, ok && access.valid
}

// ForSitePermission narrows document access to sites allowed by at least
// one of the supplied rights. Subsequent calls can only narrow it further.
func (a Access) ForSitePermission(keys ...string) Access {
	a.user = a.user.ForSitePermission(keys...)
	return a
}

// HasSite checks a server-resolved site ID. Zero means project-wide access.
func (a Access) HasSite(permission string, id int64) bool {
	return a.valid && a.user.AllowsSite(permission, id) && a.user.SiteMatches(id)
}

// HasSiteKey checks an exact configured site key. Empty means project-wide.
func (a Access) HasSiteKey(permission, key string) bool {
	if a.HasSite(permission, 0) {
		return true
	}
	if key != "" && a.user.Sites != nil {
		for _, root := range a.user.Sites.Roots {
			if root.Key == key {
				return a.HasSite(permission, root.ID)
			}
		}
	}
	return false
}

func WithThemeSite(a Access, key string) Access { a.themeSite = key; return a }
func ThemeSite(a Access) string                 { return a.themeSite }
