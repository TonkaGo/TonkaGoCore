package service

// Role administration use-cases (editor-style): validation of role
// payloads and the permission catalog for the studio. The store layer
// owns persistence; this file owns the domain rules so the handlers stay
// logic-free (ARCHITECTURE.md §3).

import (
	"fmt"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
)

// RolePermission is one entry of the global permission catalog shown in
// the studio (key + German label).
type RolePermission struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	// Group is the roles-editor heading (bundle permissions; empty for
	// the core rights).
	Group string `json:"group,omitempty"`
}

// rolePermissionCatalog lists every known global permission; unknown
// keys are rejected on save so the role table never stores noise.
var rolePermissionCatalog = []RolePermission{
	{Key: PermissionUsersManage, Label: "Benutzerverwaltung"},
	{Key: PermissionClassesManage, Label: "Klassen verwalten"},
	{Key: PermissionLanguagesManage, Label: "Sprachen verwalten"},
	{Key: PermissionAssetsUpload, Label: "Assets hochladen"},
	{Key: PermissionSettingsManage, Label: "Systemeinstellungen verwalten"},
	{Key: PermissionNewslettersManage, Label: "Newsletter verwalten"},
	{Key: PermissionObjectsAdminMode, Label: "Gesperrte Objektfelder im Admin-Modus ändern"},
	{Key: PermissionThemeFiles, Label: "Theme-Dateien bearbeiten (Templates, Layout, Theme-CSS/JS, Bricks)"},
	{Key: PermissionEventsView, Label: "Ereignis-Log ansehen", Description: "Event-Bus-Log im Studio (ohne Sicherheitsereignisse; die sehen nur Admins)."},
}

// PermissionEventsView grants the event bus log in the studio (security
// events stay admin only).
const PermissionEventsView = "events.view"

// PermissionThemeFiles lets a user (or a bundle acting for the user,
// e.g. the AI theme assistant) write the project's theme files through
// bundle.ProjectFilesHost: page templates, the layout, theme CSS/JS and
// bricks. Never Go code, configuration, core or studio files.
const PermissionThemeFiles = "theme.files"

// RolePermissionCatalog returns the known permissions (order stable).
func RolePermissionCatalog() []RolePermission {
	result := make([]RolePermission, len(rolePermissionCatalog))
	copy(result, rolePermissionCatalog)
	return result
}

// IsKnownRolePermission reports whether the key is in the catalog.
func IsKnownRolePermission(key string) bool {
	for _, entry := range rolePermissionCatalog {
		if entry.Key == key {
			return true
		}
	}
	return false
}

// RoleWorkspaceInput is the API shape of one workspace grant.
type RoleWorkspaceInput struct {
	ElementType string `json:"element_type"`
	PathPrefix  string `json:"path_prefix"`
	CanList     bool   `json:"can_list"`
	CanView     bool   `json:"can_view"`
	CanCreate   bool   `json:"can_create"`
	CanSave     bool   `json:"can_save"`
	CanPublish  bool   `json:"can_publish"`
	CanRename   bool   `json:"can_rename"`
	CanDelete   bool   `json:"can_delete"`
}

// NormalizeRoleWorkspaces validates the workspace grants of a save
// payload and converts them into domain grants. core.ErrInvalid on a
// bad element type or path, core.ErrConflict on duplicates; the DB
// constraints back the same rules.
func NormalizeRoleWorkspaces(inputs []RoleWorkspaceInput) ([]core.WorkspaceGrant, error) {
	grants := make([]core.WorkspaceGrant, 0, len(inputs))
	seen := make(map[string]bool, len(inputs))
	for _, input := range inputs {
		elementType, err := core.ParseElementType(strings.TrimSpace(input.ElementType))
		if err != nil {
			return nil, fmt.Errorf("%w: unbekannter Elementtyp %q", core.ErrInvalid, input.ElementType)
		}
		path := strings.TrimSpace(input.PathPrefix)
		if path == "" || !strings.HasPrefix(path, "/") || strings.ContainsAny(path, " \t\r\n") {
			return nil, fmt.Errorf("%w: Arbeitsbereich-Pfad %q muss mit / beginnen", core.ErrInvalid, input.PathPrefix)
		}
		// Trailing slashes would create two spellings of one prefix.
		for len(path) > 1 && strings.HasSuffix(path, "/") {
			path = strings.TrimSuffix(path, "/")
		}
		key := string(elementType) + "\x00" + path
		if seen[key] {
			return nil, fmt.Errorf("%w: doppelter Arbeitsbereich %s %s", core.ErrConflict, input.ElementType, path)
		}
		seen[key] = true
		grants = append(grants, core.WorkspaceGrant{
			ElementType: elementType,
			PathPrefix:  path,
			Rights: core.PathRights{
				List:    input.CanList,
				View:    input.CanView,
				Create:  input.CanCreate,
				Save:    input.CanSave,
				Publish: input.CanPublish,
				Rename:  input.CanRename,
				Delete:  input.CanDelete,
			},
		})
	}
	return grants, nil
}

// NormalizeRolePermissions validates the permission keys of a save
// payload against the catalog plus the extra plugin permissions the
// running bundles provide.
func NormalizeRolePermissions(keys []string, extra ...string) ([]string, error) {
	known := make(map[string]bool, len(rolePermissionCatalog)+len(extra))
	for _, entry := range rolePermissionCatalog {
		known[entry.Key] = true
	}
	for _, key := range extra {
		if trimmed := strings.TrimSpace(key); trimmed != "" {
			known[trimmed] = true
		}
	}
	result := make([]string, 0, len(keys))
	for _, key := range keys {
		trimmed := strings.TrimSpace(key)
		if trimmed == "" {
			continue
		}
		if !known[trimmed] {
			return nil, fmt.Errorf("%w: unbekanntes Recht %q", core.ErrInvalid, key)
		}
		result = append(result, trimmed)
	}
	return result, nil
}

// ValidateRoleName checks the role name is present and printable.
func ValidateRoleName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || len(trimmed) > 100 {
		return fmt.Errorf("%w: Rollenname fehlt oder zu lang", core.ErrInvalid)
	}
	return nil
}
