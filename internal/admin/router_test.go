package admin_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alexedwards/scs/pgxstore"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/storage"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func testHandler(t *testing.T) (http.Handler, *service.AuthService, *dbtest.DB) {
	handler, auth, db, _ := testState(t)
	return handler, auth, db
}

// testState exposes the full AppState for tests that drive background
// services (e.g. the schedule dispatcher) directly.
func testState(t *testing.T) (http.Handler, *service.AuthService, *dbtest.DB, *service.AppState) {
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
		DataDir:        t.TempDir(),
		LogFilter:      "info",
	}
	templates, err := render.LoadTemplateEngine(nil, "./does-not-exist")
	if err != nil {
		t.Fatalf("load templates: %v", err)
	}
	auth := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries()))
	classes := service.NewClassServiceWithMigration(store.NewObjectClasses(db.Queries()), store.NewObjects(db.Pool, db.Queries()))
	objects := service.NewObjectService(store.NewObjects(db.Pool, db.Queries()), store.NewVersions(db.Queries()), store.NewObjectClasses(db.Queries()))
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	// The brick registry is empty in tests; the wysiwyg sanitizer only
	// knows the richtext brick through this stub.
	documents.SetBricks(stubBrickTypes{"richtext": {Key: "richtext", Label: "Rich text", Fields: []core.BrickField{{Name: "text", Type: "wysiwyg"}}}})
	languages := service.NewLanguageService(store.NewLanguages(db.Queries()))
	settings := service.NewSettingsService(store.NewSettings(db.Queries()))
	binaryStore, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	assets := service.NewAssetService(store.NewAssets(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), binaryStore)
	thumbnails := service.NewThumbnailConfigService(store.NewThumbnailConfigs(db.Queries()))
	state := service.NewAppState(config, db.Pool, auth, sessions, classes, objects, languages, service.NewUserService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries())), settings, assets, documents, thumbnails)
	t.Cleanup(state.ThumbnailJobs.Wait)
	state.Roles = store.NewRoles(db.Pool, db.Queries())
	state.QuickSearch = service.NewQuickSearchService(store.NewQuickSearch(db.Queries()), nil)
	state.Schedules = service.NewScheduleService(store.NewSchedules(db.Queries()), documents, objects, store.NewAccess(db.Queries()))
	loader := func(ctx context.Context, access core.UserAccess, kind string, id int64) (string, error) {
		switch kind {
		case core.ElementKindDocument:
			document, err := documents.Get(ctx, access, id)
			if err != nil {
				return "", err
			}
			if document == nil {
				return "", core.ErrNotFound
			}
			return document.Path, nil
		case core.ElementKindAsset:
			asset, err := assets.Get(ctx, access, id)
			if err != nil {
				return "", err
			}
			if asset == nil {
				return "", core.ErrNotFound
			}
			return asset.Path, nil
		default:
			object, err := objects.Get(ctx, access, id)
			if err != nil {
				return "", err
			}
			if object == nil {
				return "", core.ErrNotFound
			}
			return object.Path, nil
		}
	}
	state.EditLocks = service.NewEditLockService(store.NewEditLocks(db.Queries()), service.UserNameLookupFunc(func(ctx context.Context, id int64) (string, error) {
		user, err := service.NewUserService(store.NewUsers(db.Queries())).Get(ctx, core.UserAccess{IsAdmin: true}, id)
		if err != nil || user == nil {
			return "", err
		}
		return user.Username, nil
	}), loader)
	state.FieldCollections = service.NewFieldCollectionService(store.NewFieldCollections(db.Queries()))
	state.Dependencies = service.NewDependenciesService(store.NewDependencies(db.Queries(), store.NewDocuments(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), store.NewObjects(db.Pool, db.Queries())))
	state.Dependencies.SetObjectService(objects)
	state.Dependencies.SetTreeServices(documents, assets)
	objects.SetCollectionStore(store.NewFieldCollections(db.Queries()))
	return admin.Router(state, render.NewThemeResolverFromEngine(templates)), auth, db, state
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

// stubBrickTypes serves the brick definitions the wysiwyg sanitizer
// needs (the real registry is empty in tests).
type stubBrickTypes map[string]core.BrickType

func (s stubBrickTypes) Type(key string) (core.BrickType, bool) {
	brick, ok := s[key]
	return brick, ok
}

func (s stubBrickTypes) Types() []core.BrickType {
	result := make([]core.BrickType, 0, len(s))
	for _, brick := range s {
		result = append(result, brick)
	}
	return result
}
