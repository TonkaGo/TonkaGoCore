package bootstrap

import (
	"context"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// UsernameLookup resolves lock holder names for the studio (admin
// read; failures leave the name empty).
func UsernameLookup(state *service.AppState) service.UserNameLookup {
	return service.UserNameLookupFunc(func(ctx context.Context, id int64) (string, error) {
		user, err := state.Users.Get(ctx, core.UserAccess{IsAdmin: true}, id)
		if err != nil || user == nil {
			return "", err
		}
		return user.Username, nil
	})
}

// OIDCRedirectURL derives the OIDC callback from the same origin the
// passkey relying party uses (falls back to the bind address).

// OIDCRedirectURL derives the OIDC callback from the same origin the
// passkey relying party uses (falls back to the bind address).
func OIDCRedirectURL(origin, bindAddr string, secure bool) string {
	base := origin
	if base == "" {
		scheme := "http"
		if secure {
			scheme = "https"
		}
		base = scheme + "://" + bindAddr
	}
	return strings.TrimSuffix(base, "/") + "/admin/api/v1/auth/oidc/callback"
}

// collectBundleBricks returns the brick FSs of bundle brick
// providers, rooted at each bundle's bricks folder. They load before
// the project bricks directory, so a disk folder with the same key
// overrides the bundle brick.
