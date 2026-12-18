package tonkago

import (
	"context"
	"fmt"

	"github.com/tonkago/tonkago/bundle"
	"github.com/tonkago/tonkago/internal/core"
)

// Directory implements bundle.DirectoryHost: users and roles for admin
// screens of bundles (limits per person or role). Admin access only;
// system access counts as admin. E-mail addresses never leave the core.
func (h *bundleHost) Directory(ctx context.Context, access bundle.Access) ([]bundle.DirectoryUser, []bundle.DirectoryRole, error) {
	if !access.Valid() {
		return nil, nil, bundle.ErrNoAccess
	}
	if !access.IsAdmin() {
		return nil, nil, fmt.Errorf("%w: nur Admins sehen Benutzer und Rollen", core.ErrForbidden)
	}
	if h.users == nil || h.roles == nil {
		return nil, nil, core.ErrNotFound
	}
	users, err := h.users.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	roles, err := h.roles.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	outUsers := make([]bundle.DirectoryUser, 0, len(users))
	for _, user := range users {
		outUsers = append(outUsers, bundle.DirectoryUser{
			ID: user.ID, Username: user.Username, DisplayName: user.DisplayName, IsAdmin: user.IsAdmin, Active: user.Active,
		})
	}
	outRoles := make([]bundle.DirectoryRole, 0, len(roles))
	for _, role := range roles {
		outRoles = append(outRoles, bundle.DirectoryRole{ID: role.ID, Name: role.Name})
	}
	return outUsers, outRoles, nil
}

// UserRoleIDs implements bundle.DirectoryHost: the role ids of the
// calling user, or of any user for admin access.
func (h *bundleHost) UserRoleIDs(ctx context.Context, access bundle.Access, userID int64) ([]int64, error) {
	if !access.Valid() {
		return nil, bundle.ErrNoAccess
	}
	if !access.IsAdmin() && access.UserID() != userID {
		return nil, fmt.Errorf("%w: Rollen fremder Benutzer", core.ErrForbidden)
	}
	if h.roles == nil {
		return nil, core.ErrNotFound
	}
	roles, err := h.roles.UserRoles(ctx, userID)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(roles))
	for _, role := range roles {
		ids = append(ids, role.ID)
	}
	return ids, nil
}

var _ bundle.DirectoryHost = (*bundleHost)(nil)
