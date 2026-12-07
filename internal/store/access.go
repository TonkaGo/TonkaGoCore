package store

import (
	"context"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store/sqlc"
)

// Access loads the authorization data a user needs (ARCHITECTURE.md §5.1).
type Access struct {
	queries *sqlc.Queries
}

func NewAccess(queries *sqlc.Queries) *Access {
	return &Access{queries: queries}
}

// Load reads global permissions and workspace grants for a user;
// core.ErrNotFound when the user is missing.
func (r *Access) Load(ctx context.Context, userID int64) (core.UserAccess, error) {
	isAdmin, err := r.queries.GetUserIsAdmin(ctx, userID)
	if err != nil {
		if mapError(err) == core.ErrNotFound {
			return core.UserAccess{}, core.ErrNotFound
		}
		return core.UserAccess{}, mapError(err)
	}

	permissions, err := r.queries.ListUserPermissions(ctx, userID)
	if err != nil {
		return core.UserAccess{}, mapError(err)
	}

	rows, err := r.queries.ListUserWorkspaces(ctx, userID)
	if err != nil {
		return core.UserAccess{}, mapError(err)
	}

	// Class whitelist (ReferenceCMS users.classes parity): the union across
	// the user's roles; no whitelisted role → empty slice (no limit).
	allowedClasses, err := r.queries.ListUserAllowedClasses(ctx, userID)
	if err != nil {
		return core.UserAccess{}, mapError(err)
	}
	classes := make([]string, 0, len(allowedClasses))
	for _, value := range allowedClasses {
		if name, ok := value.(string); ok {
			classes = append(classes, name)
		}
	}

	workspaces := make([]core.WorkspaceGrant, 0, len(rows))
	for _, row := range rows {
		elementType, err := core.ParseElementType(row.ElementType)
		if err != nil {
			return core.UserAccess{}, &InvalidDataError{Message: err.Error()}
		}
		workspaces = append(workspaces, core.WorkspaceGrant{
			RoleID:      row.RoleID,
			ElementType: elementType,
			PathPrefix:  row.PathPrefix,
			Rights: core.PathRights{
				List:    row.CanList,
				View:    row.CanView,
				Create:  row.CanCreate,
				Save:    row.CanSave,
				Publish: row.CanPublish,
				Rename:  row.CanRename,
				Delete:  row.CanDelete,
			},
		})
	}

	globalPermissions := make(map[string]bool, len(permissions))
	for _, permission := range permissions {
		globalPermissions[permission] = true
	}

	return core.UserAccess{
		IsAdmin:           isAdmin,
		GlobalPermissions: globalPermissions,
		Workspaces:        workspaces,
		AllowedClasses:    classes,
	}, nil
}
