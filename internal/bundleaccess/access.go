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

	"github.com/tonkago/tonkago/internal/core"
)

// Access is the opaque caller identity of a bundle host call. The zero
// value grants nothing (reads see nothing, writes are refused).
type Access struct {
	user   core.UserAccess
	system string
	valid  bool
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
