package core

const SiteScopePrefix = "scope.site."

type SiteBoundary struct {
	ID        int64
	Key, Path string
}

// SitePolicy is a request snapshot. Missing roots never match scoped roles.
type SitePolicy struct {
	Roles       map[int64]map[int64]bool
	Permissions map[string][]int64
	Roots       []SiteBoundary
	Required    [][]string
}

func (p *SitePolicy) Match(path string) SiteBoundary {
	var match SiteBoundary
	for _, root := range p.Roots {
		if len(root.Path) > len(match.Path) && pathMatchesPrefix(normalizePath(path), root.Path) {
			match = root
		}
	}
	return match
}

// AllowsSite preserves the union of grants across roles, including
// unrestricted grants. A site restriction cannot create a permission.
func (u UserAccess) AllowsSite(permission string, id int64) bool {
	if !u.IsAdmin && !u.GlobalPermissions[permission] {
		return false
	}
	if u.IsAdmin || u.Sites == nil {
		return true
	}
	for _, role := range u.Sites.Permissions[permission] {
		ids, limited := u.Sites.Roles[role]
		if !limited {
			return true
		}
		if id > 0 && ids[id] {
			for _, root := range u.Sites.Roots {
				if root.ID == id {
					return true
				}
			}
		}
	}
	return false
}

func (u UserAccess) ForSitePermission(keys ...string) UserAccess {
	if u.Sites != nil && !u.IsAdmin && len(keys) > 0 {
		p := *u.Sites
		p.Required = append(append([][]string{}, p.Required...), append([]string{}, keys...))
		u.Sites = &p
	}
	return u
}

func (u UserAccess) SiteMatches(id int64) bool {
	if u.IsAdmin || u.Sites == nil {
		return true
	}
	for _, group := range u.Sites.Required {
		ok := false
		for _, key := range group {
			if u.AllowsSite(key, id) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}
