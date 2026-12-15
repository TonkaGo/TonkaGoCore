package tonkago

// User CLI + identity helpers extracted from app.go.

import (
	"context"
	"fmt"
	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/sqlc"
	"io"
	"os"
	"strings"
)

func userCommand(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		//nolint:staticcheck // the trailing dots belong to the usage text
		return fmt.Errorf("usage: tonkago user create|reset-password|list ...")
	}
	config, err := service.LoadDatabaseConfig()
	if err != nil {
		return err
	}
	pool, err := store.Connect(ctx, config.URL, int32(config.MaxConnections))
	if err != nil {
		return err
	}
	defer pool.Close()

	queries := sqlc.New(pool)
	auth := service.NewAuthService(store.NewUsers(queries), store.NewAccess(queries))
	users := store.NewUsers(queries)

	switch args[0] {
	case "create":
		if len(args) < 2 {
			return fmt.Errorf("username is required")
		}
		if len(args) < 3 {
			return fmt.Errorf("email is required")
		}
		if len(args) < 4 {
			return fmt.Errorf("display name is required")
		}
		username, email, displayName := args[1], args[2], args[3]
		isAdmin := false
		for _, arg := range args {
			if arg == "--admin" {
				isAdmin = true
			}
		}
		password, err := userPassword()
		if err != nil {
			return err
		}
		user, err := auth.CreateUser(ctx, username, email, password, displayName, isAdmin)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "created user %s (id %d)\n", user.Username, user.ID)
	case "reset-password":
		if len(args) < 2 {
			return fmt.Errorf("username is required")
		}
		password, err := userPassword()
		if err != nil {
			return err
		}
		if err := auth.ResetPassword(ctx, args[1], password); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "password updated for %s\n", args[1])
	case "list":
		list, err := users.List(ctx)
		if err != nil {
			return err
		}
		for _, user := range list {
			_, _ = fmt.Fprintf(stdout, "%d\t%s\t%s\n", user.ID, user.Username, user.Email)
		}
	default:
		return fmt.Errorf("unknown user subcommand: %s", args[0])
	}
	return nil
}

func userPassword() (string, error) {
	password, ok := os.LookupEnv("TONKAGO_USER_PASSWORD")
	if !ok {
		return "", fmt.Errorf("set TONKAGO_USER_PASSWORD (never pass passwords on the command line)")
	}
	if len(password) < 8 {
		return "", fmt.Errorf("TONKAGO_USER_PASSWORD must be at least 8 characters")
	}
	return password, nil
}

// initLogging applies TONKAGO_LOG. Only the leading global level is applied
// (per-module directives are not supported).

// usernameLookup resolves lock holder names for the studio (admin
// read; failures leave the name empty).
func usernameLookup(state *service.AppState) service.UserNameLookup {
	return service.UserNameLookupFunc(func(ctx context.Context, id int64) (string, error) {
		user, err := state.Users.Get(ctx, core.UserAccess{IsAdmin: true}, id)
		if err != nil || user == nil {
			return "", err
		}
		return user.Username, nil
	})
}

// oidcRedirectURL derives the OIDC callback from the same origin the
// passkey relying party uses (falls back to the bind address).

// oidcRedirectURL derives the OIDC callback from the same origin the
// passkey relying party uses (falls back to the bind address).
func oidcRedirectURL(origin, bindAddr string, secure bool) string {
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
