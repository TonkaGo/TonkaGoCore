package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// Permission guarding user management (ARCHITECTURE.md §5.1).
const PermissionUsersManage = "users.manage"

// UserAdminStore is the persistence the user administration needs.
type UserAdminStore interface {
	List(ctx context.Context) ([]core.User, error)
	Create(ctx context.Context, user core.NewUser) (core.User, error)
	FindByID(ctx context.Context, id int64) (*core.User, error)
	Update(ctx context.Context, id int64, email, displayName, language string, active bool) (core.User, error)
	UpdatePassword(ctx context.Context, id int64, passwordHash string) error
	SetPerspective(ctx context.Context, id int64, perspective string) error
	SetRailPinned(ctx context.Context, id int64, pinned []string) error
	SetOpenTabs(ctx context.Context, id int64, tabs []core.StoredTab, active string, persist bool) error
	UpdateOwnProfile(ctx context.Context, id int64, email, displayName, language string) (core.User, error)
	CountActiveAdmins(ctx context.Context) (int64, error)
}

// UserService implements the user administration for the
// Verwaltungsbereich. Every operation requires the users.manage
// permission (default deny).
type UserService struct {
	users UserAdminStore
	// access loads a target user's rights, so a non-admin users.manage
	// holder can only take over (password, email) accounts whose
	// rights they hold themselves. nil fails closed for non-admins.
	access AccessStore
}

// NewUserService wires the service; production passes the access
// store (store.NewAccess).
func NewUserService(users UserAdminStore, access ...AccessStore) *UserService {
	service := &UserService{users: users}
	for _, loader := range access {
		if loader != nil {
			service.access = loader
		}
	}
	return service
}

// requireDominates refuses a non-admin caller when the target holds a
// global permission or a path right the caller lacks: resetting the
// password or changing the email of such an account would hand the
// caller those rights.
func (s *UserService) requireDominates(ctx context.Context, caller core.UserAccess, target *core.User) error {
	if caller.IsAdmin {
		return nil
	}
	if target.IsAdmin || s.access == nil {
		return core.ErrForbidden
	}
	targetAccess, err := s.access.Load(ctx, target.ID)
	if err != nil {
		return err
	}
	for permission, granted := range targetAccess.GlobalPermissions {
		if granted && !caller.AllowsSite(permission, 0) {
			return core.ErrForbidden
		}
	}
	for _, grant := range targetAccess.Workspaces {
		for right := core.RightList; right <= core.RightDelete; right++ {
			if grant.Rights.Allows(right) && !caller.Allows(grant.ElementType, grant.PathPrefix, right) {
				return core.ErrForbidden
			}
		}
	}
	return nil
}

// List returns all users ordered by username.
func (s *UserService) List(ctx context.Context, access core.UserAccess) ([]core.User, error) {
	if !access.HasPermission(PermissionUsersManage) {
		return nil, core.ErrForbidden
	}
	return s.users.List(ctx)
}

// Create adds a user with a hashed initial password.
func (s *UserService) Create(ctx context.Context, access core.UserAccess, username, email, displayName, password, language string, isAdmin bool) (core.User, error) {
	if !access.HasPermission(PermissionUsersManage) {
		return core.User{}, core.ErrForbidden
	}
	if isAdmin && !access.IsAdmin {
		return core.User{}, core.ErrForbidden
	}
	if err := DefaultPasswordPolicy.Validate(password, username, email); err != nil {
		var policyErr *PasswordPolicyError
		if errors.As(err, &policyErr) {
			return core.User{}, &ValidationError{Message: policyErr.Message, Fields: map[string][]string{"password": {policyErr.Code}}}
		}
		return core.User{}, err
	}
	passwordHash, err := HashPassword(password)
	if err != nil {
		return core.User{}, err
	}
	return s.users.Create(ctx, core.NewUser{
		Username:     username,
		Email:        email,
		PasswordHash: passwordHash,
		DisplayName:  displayName,
		Language:     languageOrDefault(language),
		IsAdmin:      isAdmin,
	})
}

// Get returns a user; it requires users.manage.
func (s *UserService) Get(ctx context.Context, access core.UserAccess, id int64) (*core.User, error) {
	if !access.HasPermission(PermissionUsersManage) {
		return nil, core.ErrForbidden
	}
	return s.users.FindByID(ctx, id)
}

// Update changes profile fields and the active flag; username and admin
// flag stay untouched. Like ResetPassword, a non-admin users.manage
// holder must not modify admin accounts at all (deactivating every
// admin or diverting an admin's email/2FA codes would lock the
// operators out), and the last active admin can never be deactivated.
func (s *UserService) Update(ctx context.Context, access core.UserAccess, id int64, email, displayName, language string, active bool) (core.User, error) {
	if !access.HasPermission(PermissionUsersManage) {
		return core.User{}, core.ErrForbidden
	}
	target, err := s.users.FindByID(ctx, id)
	if err != nil {
		return core.User{}, err
	}
	if target == nil {
		return core.User{}, core.ErrNotFound
	}
	if target.IsAdmin && !access.IsAdmin {
		return core.User{}, core.ErrForbidden
	}
	// Byte-equal, not case-folded: Unicode simple folding would treat a
	// different address (e.g. U+017F for s, U+212A for k) as unchanged
	// and skip the dominance check, so mail for the target could be
	// diverted to a look-alike mailbox.
	if strings.TrimSpace(email) != strings.TrimSpace(target.Email) {
		if err := s.requireDominates(ctx, access, target); err != nil {
			return core.User{}, err
		}
	}
	if target.IsAdmin && target.Active && !active {
		count, err := s.users.CountActiveAdmins(ctx)
		if err != nil {
			return core.User{}, err
		}
		if count <= 1 {
			return core.User{}, fmt.Errorf("%w: the last active administrator cannot be deactivated", core.ErrConflict)
		}
	}
	return s.users.Update(ctx, id, email, displayName, language, active)
}

func (s *UserService) UpdateOwnProfile(ctx context.Context, userID int64, email, displayName, language string) (core.User, error) {
	email, displayName, language = strings.TrimSpace(email), strings.TrimSpace(displayName), strings.TrimSpace(language)
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || displayName == "" || language == "" {
		return core.User{}, fmt.Errorf("%w: valid email, display name and language are required", core.ErrInvalid)
	}
	return s.users.UpdateOwnProfile(ctx, userID, email, displayName, language)
}

// MaxRailPinned caps the per-user rail list so a client cannot grow
// unbounded state through repeated pinning.
const MaxRailPinned = 64

// railKeyPattern constrains a pinned key to the shared key shape the
// studio builds (kind-prefixed, url-safe segments).
var railKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9:._/-]{0,127}$`)

// SetRailPinned stores the user's ordered rail pin list; users may
// set their own, admins any. Keys are deduplicated; unknown shapes
// are refused so the stored list stays renderable.
func (s *UserService) SetRailPinned(ctx context.Context, access core.UserAccess, id int64, pinned []string) error {
	if access.UserID != id && !access.HasPermission(PermissionUsersManage) {
		return core.ErrForbidden
	}
	if len(pinned) > MaxRailPinned {
		return fmt.Errorf("%w: at most %d pinned entries", core.ErrInvalid, MaxRailPinned)
	}
	seen := make(map[string]bool, len(pinned))
	clean := make([]string, 0, len(pinned))
	for _, key := range pinned {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if !railKeyPattern.MatchString(key) {
			return fmt.Errorf("%w: invalid rail key %q", core.ErrInvalid, key)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		clean = append(clean, key)
	}
	return s.users.SetRailPinned(ctx, id, clean)
}

// MaxOpenTabs caps the per-user persisted tab list.
const MaxOpenTabs = 64

// studioTabKind is the form of a tab type. The studio owns the list of its
// types and drops unknown ones when it restores the tabs; a second list
// here refused all tabs of a user as soon as the studio got a new type.
var studioTabKind = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

// SetOpenTabs stores the user's persisted studio tabs (ordered list
// plus active key); users may set their own, admins any. With
// persist=false the stored list is cleared so a reload starts fresh.
func (s *UserService) SetOpenTabs(ctx context.Context, access core.UserAccess, id int64, tabs []core.StoredTab, active string, persist bool) error {
	if access.UserID != id && !access.HasPermission(PermissionUsersManage) {
		return core.ErrForbidden
	}
	if len(tabs) > MaxOpenTabs {
		return fmt.Errorf("%w: at most %d open tabs", core.ErrInvalid, MaxOpenTabs)
	}
	clean := make([]core.StoredTab, 0, len(tabs))
	seen := make(map[string]bool, len(tabs))
	for _, tab := range tabs {
		kind := strings.TrimSpace(tab.Kind)
		if !studioTabKind.MatchString(kind) {
			return fmt.Errorf("%w: invalid tab type %q", core.ErrInvalid, kind)
		}
		if len(tab.Ref) == 0 || len(tab.Ref) > 100 {
			return fmt.Errorf("%w: invalid tab reference", core.ErrInvalid)
		}
		var refValue any
		if err := json.Unmarshal(tab.Ref, &refValue); err != nil {
			return fmt.Errorf("%w: invalid tab reference", core.ErrInvalid)
		}
		refKey := ""
		switch ref := refValue.(type) {
		case float64:
			if ref < 0 || ref != float64(int64(ref)) {
				return fmt.Errorf("%w: invalid tab reference", core.ErrInvalid)
			}
			refKey = strconv.FormatInt(int64(ref), 10)
		case string:
			// Empty is the overview of a list page.
			refKey = ref
		default:
			return fmt.Errorf("%w: invalid tab reference", core.ErrInvalid)
		}
		// Same form as in the Studio, so the active tab is found again.
		key := kind + ":" + refKey
		if seen[key] {
			continue
		}
		seen[key] = true
		title := strings.TrimSpace(tab.Title)
		if runes := []rune(title); len(runes) > 200 {
			title = string(runes[:200])
		}
		clean = append(clean, core.StoredTab{Kind: kind, Ref: tab.Ref, Title: title, Pinned: tab.Pinned})
	}
	// active must name one of the cleaned tabs; otherwise it is stored
	// unbounded and never displayed, so an unknown or oversized key is
	// cleared instead of written back into the user row.
	if active != "" && !seen[active] {
		active = ""
	}
	if !persist {
		clean = []core.StoredTab{}
		active = ""
	}
	return s.users.SetOpenTabs(ctx, id, clean, active, persist)
}

// SetPerspective stores the user's default studio area
// ('content' | 'admin'); users may set their own, admins any.
func (s *UserService) SetPerspective(ctx context.Context, access core.UserAccess, id int64, perspective string) error {
	if perspective != "content" && perspective != "admin" {
		return fmt.Errorf("%w: unknown perspective %q", core.ErrInvalid, perspective)
	}
	if access.UserID != id && !access.HasPermission(PermissionUsersManage) {
		return core.ErrForbidden
	}
	return s.users.SetPerspective(ctx, id, perspective)
}

// ResetPassword sets a new password for a user.
func (s *UserService) ResetPassword(ctx context.Context, access core.UserAccess, id int64, password string) error {
	if !access.HasPermission(PermissionUsersManage) {
		return core.ErrForbidden
	}
	target, err := s.users.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if target == nil {
		return core.ErrNotFound
	}
	if err := s.requireDominates(ctx, access, target); err != nil {
		return err
	}
	if err := DefaultPasswordPolicy.Validate(password, target.Username, target.Email); err != nil {
		var policyErr *PasswordPolicyError
		if errors.As(err, &policyErr) {
			return &ValidationError{Message: policyErr.Message, Fields: map[string][]string{"password": {policyErr.Code}}}
		}
		return err
	}
	passwordHash, err := HashPassword(password)
	if err != nil {
		return err
	}
	return s.users.UpdatePassword(ctx, id, passwordHash)
}

// languageOrDefault fills the studio language of a new user.
func languageOrDefault(language string) string {
	if language == "" {
		return "en"
	}
	return language
}
