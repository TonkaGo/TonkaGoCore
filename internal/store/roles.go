package store

// Role administration persistence (roles bundle global permissions
// and per-path workspace grants).

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// RoleView is the studio-facing role shape.
type RoleView struct {
	ID             int64    `json:"id"`
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	UserCount      int64    `json:"user_count"`
	AllowedClasses []string `json:"allowed_classes"`
}

// Roles provides the role administration persistence.
type Roles struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
}

func NewRoles(pool *pgxpool.Pool, queries *sqlc.Queries) *Roles {
	return &Roles{pool: pool, queries: queries}
}

// RoleDefinition is the complete editable state of a role.
type RoleDefinition struct {
	Name           string
	Description    string
	AllowedClasses []string
	Permissions    []string
	Workspaces     []core.WorkspaceGrant
}

// RoleSave is a stored role with the permission keys the save changed.
type RoleSave struct {
	Role    RoleView
	Added   []string
	Removed []string
}

// Save creates (id 0) or replaces a role with its permissions and
// workspace grants in one transaction, so a failed save never leaves a
// role with half of its rights. ErrNotFound when id is unknown.
func (r *Roles) Save(ctx context.Context, id int64, role RoleDefinition) (RoleSave, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return RoleSave{}, mapError(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	scoped := &Roles{pool: r.pool, queries: r.queries.WithTx(tx)}

	var result RoleSave
	var before []string
	if id == 0 {
		result.Role, err = scoped.Create(ctx, role.Name, role.Description, role.AllowedClasses)
	} else {
		// The update locks the role row; concurrent saves run in turn.
		result.Role, err = scoped.Update(ctx, id, role.Name, role.Description, role.AllowedClasses)
		if err == nil {
			before, err = scoped.Permissions(ctx, id)
		}
	}
	if err != nil {
		return RoleSave{}, err
	}
	id = result.Role.ID
	if err := scoped.SetPermissions(ctx, id, role.Permissions); err != nil {
		return RoleSave{}, err
	}
	if err := scoped.ClearWorkspaces(ctx, id); err != nil {
		return RoleSave{}, err
	}
	for _, grant := range role.Workspaces {
		if err := scoped.AddWorkspace(ctx, id, grant); err != nil {
			return RoleSave{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return RoleSave{}, mapError(err)
	}
	result.Added = missingFrom(role.Permissions, before)
	result.Removed = missingFrom(before, role.Permissions)
	return result, nil
}

// missingFrom returns the values that other does not contain.
func missingFrom(values, other []string) []string {
	missing := []string{}
	for _, value := range values {
		if !slices.Contains(other, value) {
			missing = append(missing, value)
		}
	}
	return missing
}

// List returns all roles with user counts.
func (r *Roles) List(ctx context.Context) ([]RoleView, error) {
	rows, err := r.queries.ListRoles(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	result := make([]RoleView, 0, len(rows))
	for _, row := range rows {
		result = append(result, RoleView{
			ID: row.ID, Name: row.Name, Description: derefString(row.Description),
			UserCount: row.UserCount, AllowedClasses: row.AllowedClasses,
		})
	}
	return result, nil
}

// Get returns one role (nil when missing).
func (r *Roles) Get(ctx context.Context, id int64) (*RoleView, error) {
	row, err := r.queries.GetRole(ctx, id)
	if err != nil {
		if errors.Is(mapError(err), core.ErrNotFound) {
			return nil, nil
		}
		return nil, mapError(err)
	}
	return &RoleView{
		ID: row.ID, Name: row.Name, Description: derefString(row.Description),
		UserCount: row.UserCount, AllowedClasses: row.AllowedClasses,
	}, nil
}

// Create stores a role; ConflictError on a duplicate name.
func (r *Roles) Create(ctx context.Context, name, description string, allowedClasses []string) (RoleView, error) {
	if allowedClasses == nil {
		allowedClasses = []string{}
	}
	row, err := r.queries.InsertRole(ctx, sqlc.InsertRoleParams{
		Name: name, Description: nullString(description), AllowedClasses: allowedClasses,
	})
	if err != nil {
		return RoleView{}, mapError(err)
	}
	return RoleView{
		ID: row.ID, Name: row.Name, Description: derefString(row.Description),
		AllowedClasses: row.AllowedClasses,
	}, nil
}

// Update replaces name/description/allowed classes; ErrNotFound when
// missing.
func (r *Roles) Update(ctx context.Context, id int64, name, description string, allowedClasses []string) (RoleView, error) {
	if allowedClasses == nil {
		allowedClasses = []string{}
	}
	row, err := r.queries.UpdateRole(ctx, sqlc.UpdateRoleParams{
		ID: id, Name: name, Description: nullString(description), AllowedClasses: allowedClasses,
	})
	if err != nil {
		return RoleView{}, mapError(err)
	}
	return RoleView{
		ID: row.ID, Name: row.Name, Description: derefString(row.Description),
		AllowedClasses: row.AllowedClasses,
	}, nil
}

// AllowedClassesForUser resolves the class whitelist of a user (union
// across the assigned roles; an empty slice means no restriction — any
// role without a whitelist lifts it).
func (r *Roles) AllowedClassesForUser(ctx context.Context, userID int64) ([]string, error) {
	rows, err := r.queries.ListUserAllowedClasses(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	classes := make([]string, 0, len(rows))
	for _, row := range rows {
		if value, ok := row.(string); ok {
			classes = append(classes, value)
		}
	}
	return classes, nil
}

// Delete removes a role; ErrNotFound when missing.
func (r *Roles) Delete(ctx context.Context, id int64) error {
	affected, err := r.queries.DeleteRole(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// Permissions returns the global permission keys of a role.
func (r *Roles) Permissions(ctx context.Context, id int64) ([]string, error) {
	return r.queries.ListRolePermissions(ctx, id)
}

// SetPermissions replaces the global permission set of a role.
func (r *Roles) SetPermissions(ctx context.Context, id int64, permissions []string) error {
	// Keep scope markers and the permissions they restrict in a single statement.
	if permissions == nil {
		permissions = []string{}
	}
	if err := r.queries.ReplaceRolePermissions(ctx, sqlc.ReplaceRolePermissionsParams{RoleID: id, Keys: permissions}); err != nil {
		return mapError(err)
	}
	return nil
}

// Workspaces returns the workspace grants of a role.
func (r *Roles) Workspaces(ctx context.Context, id int64) ([]core.WorkspaceGrant, error) {
	rows, err := r.queries.ListRoleWorkspaces(ctx, id)
	if err != nil {
		return nil, mapError(err)
	}
	grants := make([]core.WorkspaceGrant, 0, len(rows))
	for _, row := range rows {
		elementType, err := core.ParseElementType(row.ElementType)
		if err != nil {
			return nil, &InvalidDataError{Message: err.Error()}
		}
		grants = append(grants, core.WorkspaceGrant{
			RoleID:      row.RoleID,
			ElementType: elementType,
			PathPrefix:  row.PathPrefix,
			Rights: core.PathRights{
				List: row.CanList, View: row.CanView, Create: row.CanCreate,
				Save: row.CanSave, Publish: row.CanPublish, Rename: row.CanRename, Delete: row.CanDelete,
			},
		})
	}
	return grants, nil
}

// AddWorkspace appends one workspace grant to a role.
func (r *Roles) AddWorkspace(ctx context.Context, id int64, grant core.WorkspaceGrant) error {
	_, err := r.queries.InsertRoleWorkspace(ctx, sqlc.InsertRoleWorkspaceParams{
		RoleID: id, ElementType: string(grant.ElementType), PathPrefix: grant.PathPrefix,
		CanList: grant.Rights.List, CanView: grant.Rights.View, CanCreate: grant.Rights.Create,
		CanSave: grant.Rights.Save, CanPublish: grant.Rights.Publish, CanRename: grant.Rights.Rename, CanDelete: grant.Rights.Delete,
	})
	return mapError(err)
}

// ClearWorkspaces removes all workspace grants of a role.
func (r *Roles) ClearWorkspaces(ctx context.Context, id int64) error {
	_, err := r.queries.DeleteRoleWorkspaces(ctx, id)
	return mapError(err)
}

// AssignUser links a role to a user.
func (r *Roles) AssignUser(ctx context.Context, userID, roleID int64) error {
	return mapError(r.queries.AssignUserRole(ctx, sqlc.AssignUserRoleParams{UserID: userID, RoleID: roleID}))
}

// UnassignUser removes the link; ErrNotFound when missing.
func (r *Roles) UnassignUser(ctx context.Context, userID, roleID int64) error {
	affected, err := r.queries.UnassignUserRole(ctx, sqlc.UnassignUserRoleParams{UserID: userID, RoleID: roleID})
	if err != nil {
		return mapError(err)
	}
	if affected == 0 {
		return core.ErrNotFound
	}
	return nil
}

// UserRoles lists the roles of a user.
func (r *Roles) UserRoles(ctx context.Context, userID int64) ([]RoleView, error) {
	rows, err := r.queries.ListUserRoles(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	result := make([]RoleView, 0, len(rows))
	for _, row := range rows {
		result = append(result, RoleView{ID: row.ID, Name: row.Name, Description: derefString(row.Description)})
	}
	return result, nil
}

// nullString maps "" to SQL NULL.
func nullString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
