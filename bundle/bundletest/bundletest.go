// Package bundletest helps bundles test against a real database: a
// throwaway, migrated database and caller identities. It works in test
// binaries only; production code gets an Access from the host.
package bundletest

import (
	"io/fs"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func testOnly(t testing.TB) {
	if t == nil || !testing.Testing() {
		panic("bundletest is for tests only")
	}
	t.Helper()
}

// DB creates a fresh database with the core migrations and the
// migrations of one bundle, and drops it after the test. The test is
// skipped when TEST_DATABASE_URL is not set.
func DB(t *testing.T, bundleKey string, migrations fs.FS) *pgxpool.Pool {
	testOnly(t)
	db := dbtest.New(t)
	if migrations != nil {
		if err := store.MigrateBundle(db.Ctx, db.URL, bundleKey, migrations); err != nil {
			t.Fatalf("migrate bundle %s: %v", bundleKey, err)
		}
	}
	return db.Pool
}

// UserAccess is a studio user with the given global permissions.
func UserAccess(t testing.TB, userID int64, admin bool, permissions ...string) bundle.Access {
	testOnly(t)
	granted := make(map[string]bool, len(permissions))
	for _, permission := range permissions {
		granted[permission] = true
	}
	return bundleaccess.FromUser(core.UserAccess{UserID: userID, IsAdmin: admin, GlobalPermissions: granted})
}

// SystemAccess is the identity bundle.Host.SystemAccess returns.
func SystemAccess(t testing.TB, reason string) bundle.Access {
	testOnly(t)
	return bundleaccess.System(reason)
}
