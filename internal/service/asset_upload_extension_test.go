package service_test

// Regression test: uploads that could carry executable code are
// refused by the extension blocklist before anything is stored.

import (
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/storage"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func TestUploadRejectsExecutableExtensions(t *testing.T) {
	db := dbtest.New(t)
	binaryStore, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "ext-admin", "ext-admin@example.com", "s3cret-password", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	assets := service.NewAssetService(store.NewAssets(db.Queries()), store.NewAssets(db.Queries()), binaryStore)
	for _, name := range []string{"payload.php", "run.sh", "app.exe", "code.js", "page.html", "script.vbs", "tool.jar"} {
		_, err := assets.Upload(db.Ctx, adminAccess(), user.ID, nil, name, strings.NewReader("content"))
		if err == nil {
			t.Fatalf("upload of %s was accepted", name)
		}
		if !strings.Contains(err.Error(), "ausführbarem Inhalt") {
			t.Fatalf("unexpected error for %s: %v", name, err)
		}
	}
}
