package admin_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alexedwards/scs/pgxstore"

	"github.com/tonkago/tonkago/internal/admin"
	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/storage"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func testHandler(t *testing.T) (http.Handler, *service.AuthService, *dbtest.DB) {
	t.Helper()
	db := dbtest.New(t)

	sessionStore := pgxstore.NewWithCleanupInterval(db.Pool, 0)
	t.Cleanup(sessionStore.StopCleanup)
	sessions := service.NewSessionManagerWithStore(sessionStore, false)

	config := service.Config{
		DatabaseURL:    db.URL,
		BindAddr:       "127.0.0.1:0",
		MaxConnections: 1,
		SessionSecret:  "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		CookieSecure:   false,
		DataDir:        "./data",
		LogFilter:      "info",
	}
	templates, err := render.LoadTemplateEngine(nil, "./does-not-exist")
	if err != nil {
		t.Fatalf("load templates: %v", err)
	}
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	classes := service.NewClassServiceWithMigration(store.NewObjectClasses(db.Queries()), store.NewObjects(db.Pool, db.Queries()))
	objects := service.NewObjectService(store.NewObjects(db.Pool, db.Queries()), store.NewVersions(db.Queries()), store.NewObjectClasses(db.Queries()))
	languages := service.NewLanguageService(store.NewLanguages(db.Queries()))
	settings := service.NewSettingsService(store.NewSettings(db.Queries()))
	binaryStore, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	assets := service.NewAssetService(store.NewAssets(db.Queries()), store.NewAssets(db.Queries()), binaryStore)
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	thumbnails := service.NewThumbnailConfigService(store.NewThumbnailConfigs(db.Queries()))
	state := service.NewAppState(config, db.Pool, auth, sessions, classes, objects, languages, service.NewUserService(store.NewUsers(db.Queries())), settings, assets, documents, thumbnails)
	state.Roles = store.NewRoles(db.Queries())
	state.QuickSearch = service.NewQuickSearchService(store.NewQuickSearch(db.Queries()), nil)
	return admin.Router(state, templates), auth, db
}

// Without a dist directory every /admin page (including /admin and
// /admin/login) explains that the studio build is missing; the API keeps
// working.
func TestAdminServesSPAHintWithoutDist(t *testing.T) {
	handler, _, _ := testHandler(t)

	for _, target := range []string{"/admin", "/admin/login", "/admin/anything"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
		if recorder.Code != http.StatusNotImplemented {
			t.Fatalf("%s = %d, want 501", target, recorder.Code)
		}
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/admin/api/v1/auth/me", nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("api = %d, want 401", recorder.Code)
	}
}
