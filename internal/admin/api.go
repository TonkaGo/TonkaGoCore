package admin

// JSON API of the studio (ARCHITECTURE.md §14): /admin/api/v1. Handlers
// contain no business logic; they decode requests, call the services and
// map domain errors onto the API error envelope.

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// apiError is the envelope of every non-2xx response.
type apiError struct {
	Error struct {
		Code    string              `json:"code"`
		Message string              `json:"message"`
		Fields  map[string][]string `json:"fields,omitempty"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	_ = encoder.Encode(payload)
}

// writeExtraJSON sends a payload with additional top-level keys (e.g. the
// data-loss analysis riding along with the error envelope).
func writeExtraJSON(w http.ResponseWriter, status int, payload map[string]any, extra map[string]any) {
	full := make(map[string]any, len(payload)+len(extra))
	for key, value := range payload {
		full[key] = value
	}
	for key, value := range extra {
		full[key] = value
	}
	writeJSON(w, status, full)
}

// writeAPIError answers with the error envelope. message is the English
// text of the code; the reader gets it in the Studio language.
func writeAPIError(w http.ResponseWriter, r *http.Request, status int, code, message string, fieldErrors map[string][]string) {
	envelope := apiError{}
	envelope.Error.Code = code
	envelope.Error.Message = localize(r, message)
	envelope.Error.Fields = fieldErrors
	writeJSON(w, status, envelope)
}

// mapServiceError translates domain errors onto status, code and message.
func mapServiceError(err error) (int, string, string, map[string][]string) {
	if code, status, ok := core.CodeOf(err); ok {
		return status, code, stripErrorPrefix(err), nil
	}
	switch {
	case errors.Is(err, core.ErrForbidden):
		return http.StatusForbidden, "forbidden", "You do not have permission to do this.", nil
	case errors.Is(err, core.ErrNotFound):
		return http.StatusNotFound, "not_found", "Not found.", nil
	case errors.Is(err, core.ErrConflict):
		// Conflicts carry the domain detail (e.g. a stale
		// version); the sentinel prefix stays stripped.
		return http.StatusConflict, "conflict", stripErrorPrefix(err), nil
	case errors.As(err, new(*core.HookVetoError)):
		// A before-hook veto: the hook's own message explains why.
		var veto *core.HookVetoError
		_ = errors.As(err, &veto)
		return http.StatusConflict, "conflict", veto.Message, nil
	case errors.Is(err, core.ErrInvalid):
		return http.StatusBadRequest, "bad_request", stripErrorPrefix(err), nil
	case errors.Is(err, service.ErrInvalidCredentials), errors.Is(err, service.ErrInactiveUser):
		// Intentionally generic (ARCHITECTURE.md §13).
		return http.StatusUnauthorized, "invalid_credentials", "Invalid credentials.", nil
	case errors.As(err, new(*service.RateLockedError)):
		// Same generic message: an attacker learns nothing about the lock.
		return http.StatusUnauthorized, "invalid_credentials", "Invalid credentials.", nil
	}
	var validationErrors *fields.ValidationErrors
	if errors.As(err, &validationErrors) {
		return http.StatusBadRequest, "validation_failed", validationErrors.Error(), validationErrors.Fields()
	}
	var schemaErr *fields.SchemaError
	if errors.As(err, &schemaErr) {
		return http.StatusBadRequest, "validation_failed", schemaErr.Error(), nil
	}
	var validationErr *service.ValidationError
	if errors.As(err, &validationErr) {
		return http.StatusBadRequest, "validation_failed", validationErr.Message, validationErr.Fields
	}
	return http.StatusInternalServerError, "internal_error", "internal server error", nil
}

// stripErrorPrefix shows a wrapped domain error without the sentinel
// prefix (e.g. "invalid: Link-Ziel fehlt" → "Link-Ziel fehlt").
func stripErrorPrefix(err error) string {
	message := err.Error()
	for _, sentinel := range []string{core.ErrInvalid.Error(), core.ErrConflict.Error()} {
		prefix := sentinel + ": "
		message = strings.TrimPrefix(message, prefix)
	}
	return message
}

// respondError maps a domain error and writes the envelope; it logs
// unexpected errors like the HTML handlers did.
func respondError(w http.ResponseWriter, r *http.Request, err error) {
	var dataLossWarning *service.DataLossWarning
	if errors.As(err, &dataLossWarning) {
		respondDataLoss(w, r, dataLossWarning)
		return
	}
	status, code, message, fieldErrors := mapServiceError(err)
	if status == http.StatusInternalServerError {
		internalError(w, r, err)
		return
	}
	writeAPIError(w, r, status, code, message, fieldErrors)
}

// respondDataLoss answers 422 with the error envelope and the field
// change analysis as extra keys so the UI can present the warnings.
func respondDataLoss(w http.ResponseWriter, r *http.Request, warning *service.DataLossWarning) {
	envelope := apiError{}
	envelope.Error.Code = "data_loss"
	envelope.Error.Message = localize(r, warning.Message)
	changes := slices.Clone(warning.Changes)
	for i := range changes {
		changes[i].Reason = localize(r, changes[i].Reason)
	}
	reasons := make([]string, len(warning.Reasons))
	for i, reason := range warning.Reasons {
		// "field: reason"
		field, text, found := strings.Cut(reason, ": ")
		if !found {
			reasons[i] = localize(r, reason)
			continue
		}
		reasons[i] = field + ": " + localize(r, text)
	}
	writeExtraJSON(w, http.StatusUnprocessableEntity, map[string]any{
		"error": envelope.Error,
	}, map[string]any{
		"changes": changes,
		"reasons": reasons,
	})
}

// decodeJSON reads the request body with UseNumber so object data keeps
// the project-wide JSON convention (integer/float distinction). The
// body is capped (16 MiB) so oversized payloads cannot exhaust
// memory; handlers needing a tighter limit wrap the body themselves
// before calling decodeJSON (login uses 64 KiB).
func decodeJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 16<<20))
	decoder.UseNumber()
	return decoder.Decode(target)
}

// accessAllowsClass reports whether the caller may see a class
// definition: admins and classes.manage holders see all classes,
// everyone else only classes in their AllowedClasses whitelist
// (empty whitelist = no restriction, mirroring object creation).
func accessAllowsClass(access core.UserAccess, class core.ObjectClass) bool {
	if access.IsAdmin || access.HasPermission(service.PermissionClassesManage) {
		return true
	}
	if len(access.AllowedClasses) == 0 {
		return true
	}
	for _, allowed := range access.AllowedClasses {
		if allowed == class.Key || allowed == class.Name {
			return true
		}
	}
	return false
}

// Router builds the JSON API routes under /admin/api/v1. They share the
// session middleware with the legacy HTML routes until the studio pages
// are retired.
func apiRouter(state *service.AppState, themes *render.ThemeResolver, plugins ...PluginRegistration) chi.Router {
	api := chi.NewRouter()
	// Writes from the studio protect locked class fields; the admin-mode
	// header lifts that for users holding objects.admin_mode.
	api.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(service.WithStudioWrite(r.Context(), r.Header.Get("X-Tonkago-Admin-Mode") == "1")))
		})
	})
	api.Get("/plugins", func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		language := userLanguage(r.Context(), state, userID)
		// Plugins with manifest permissions are only visible to users
		// who hold them (admins see everything); the route guard applies
		// the same check at request time.
		payload := make([]PluginRegistration, 0, len(plugins))
		texts := studioLanguage(r.Context(), state, language)
		for _, plugin := range plugins {
			if !plugin.Allows(access) {
				continue
			}
			plugin = plugin.localized(texts)
			plugin.Navigation = plugin.visibleNavigation(r.Context(), access, language)
			plugin.Description = plugin.label(language, plugin.Description)
			plugin.Handler = nil
			payload = append(payload, plugin)
		}
		writeJSON(w, http.StatusOK, payload)
	})
	api.Post("/auth/login", apiLogin(state))
	registerSecurityRoutes(api, state)
	api.Post("/auth/logout", apiWithCSRF(state, apiLogout(state)))
	api.Get("/auth/me", apiMe(state))
	api.Put("/auth/me", apiWithCSRF(state, apiUpdateOwnProfile(state)))
	api.Post("/auth/me/password", apiWithCSRF(state, apiChangeOwnPassword(state)))
	mountAvatarAPI(api, state)
	api.Put("/auth/me/rail", apiWithCSRF(state, apiSetRailPinned(state)))
	api.Put("/auth/me/tabs", apiWithCSRF(state, apiSetOpenTabs(state)))
	api.Get("/events", apiEvents(state))
	registerSearchRoutes(api, state)
	registerClassIORoutes(api, state)
	registerFieldCollectionIORoutes(api, state)
	registerLanguageIORoutes(api, state)
	registerSelectOptionIORoutes(api, state)
	registerFieldCollectionRoutes(api, state)
	registerSelectOptionRoutes(api, state)
	registerQuantityValueRoutes(api, state)
	registerElementExtrasRoutes(api, state)
	registerTemplateRoutes(api, state, themes)
	registerRecycleRoutes(api, state)
	registerZipRoutes(api, state)
	registerRoleRoutes(api, state, plugins...)
	registerWorkflowRoutes(api, state)
	registerRedirectRoutes(api, state)
	registerStaticRouteRoutes(api, state)
	registerScheduleRoutes(api, state)
	registerEditLockRoutes(api, state)
	registerEmailRoutes(api, state)
	api.Post("/cache/clear", apiWithCSRF(state, apiClearCache(state, themes)))
	api.Get("/documents/{id}/cache", apiPageCache(state, themes))
	api.Post("/documents/{id}/cache", apiWithCSRF(state, apiPageCache(state, themes)))
	api.Get("/jobs", apiListJobs(state))
	api.Get("/event-log", apiEventLog(state))
	api.Get("/event-log/subscribers", apiEventSubscribers(state))
	api.Get("/error-log", apiErrorLog(state))
	api.Post("/jobs/{id}/cancel", apiWithCSRF(state, apiCancelJob(state)))
	api.Get("/jobs/schedules", apiListSchedules(state))
	api.Post("/jobs/schedules/{name}/run", apiWithCSRF(state, apiRunSchedule(state)))
	api.Get("/jobs/schedules/logs", apiListScheduleLogs(state))
	api.Put("/users/{id}/perspective", apiWithCSRF(state, apiSetUserPerspective(state)))
	api.Get("/classes", apiListClasses(state))
	api.Post("/classes", apiWithCSRF(state, apiCreateClass(state)))
	api.Get("/classes/{id}", apiGetClass(state))
	api.Put("/classes/{id}", apiWithCSRF(state, apiUpdateClass(state)))
	api.Delete("/classes/{id}", apiWithCSRF(state, apiDeleteClass(state)))
	api.Put("/classes/{id}/icon", apiWithCSRF(state, apiSetClassIcon(state)))
	api.Get("/objects", apiListObjects(state))
	api.Get("/objects/grid", apiObjectGrid(state))
	api.Post("/objects", apiWithCSRF(state, apiCreateObject(state)))
	api.Post("/objects/import", apiWithCSRF(state, apiImportObjects(state)))
	api.Post("/objects/export", apiWithCSRF(state, apiExportObjects(state)))
	api.Get("/objects/{id}", apiGetObject(state))
	api.Get("/objects/{id}/versions/{version}", apiObjectVersionData(state))
	api.Delete("/objects/{id}/versions/{version}", apiWithCSRF(state, apiDeleteVersion(state, state.Objects.DeleteVersion)))
	api.Get("/search", apiSearch(state))
	api.Get("/documents", apiListDocuments(state))
	api.Get("/documents/grid", apiDocumentGrid(state))
	api.Get("/documents/sites", apiListDocumentSites(state))
	api.Get("/documents/bricks", apiBrickTypes(state))
	api.Get("/documents/areas", apiDocumentAreas(state))
	api.Get("/bricks", apiBrickTypes(state))
	api.Get("/editables", apiEditableTypes(state))
	api.Get("/wysiwyg/styles", apiWysiwygStyles(state))
	api.Post("/extensions/reload", apiWithCSRF(state, apiReloadExtensions(state, themes)))
	api.Post("/documents", apiWithCSRF(state, apiCreateDocument(state)))
	api.Get("/documents/{id}", apiGetDocument(state))
	api.Get("/documents/{id}/preview", apiDocumentPreview(state, themes))
	api.Post("/documents/{id}/brick-preview", apiWithCSRF(state, apiBrickPreview(state)))
	api.Put("/documents/{id}/settings", apiWithCSRF(state, apiUpdateDocumentSettings(state)))
	api.Post("/documents/{id}/publish", apiWithCSRF(state, apiPublishDocument(state)))
	api.Post("/documents/{id}/unpublish", apiWithCSRF(state, apiUnpublishDocument(state)))
	api.Post("/documents/{id}/save", apiWithCSRF(state, apiSaveDocument(state)))
	api.Put("/documents/{id}/draft", apiWithCSRF(state, apiPutDocumentDraft(state)))
	api.Get("/documents/{id}/draft", apiGetDocumentDraft(state))
	api.Delete("/documents/{id}/draft", apiWithCSRF(state, apiDeleteDocumentDraft(state)))
	api.Get("/documents/{id}/versions", apiDocumentVersions(state))
	api.Delete("/documents/{id}/versions/{version}", apiWithCSRF(state, apiDeleteVersion(state, state.Documents.DeleteVersion)))
	api.Get("/documents/{id}/versions/{version}", apiDocumentVersionData(state))
	api.Get("/documents/{id}/versions/{version}/preview", apiDocumentVersionPreview(state, themes))
	api.Post("/documents/{id}/versions/{version}/publish", apiWithCSRF(state, apiPublishDocumentVersion(state)))
	api.Post("/documents/{id}/restore", apiWithCSRF(state, apiRestoreDocumentVersion(state)))
	api.Post("/documents/{id}/convert", apiWithCSRF(state, apiConvertDocument(state)))
	api.Get("/documents/{id}/translations", apiDocumentTranslations(state))
	api.Get("/translation-status", apiTranslationStatus(state))
	api.Post("/documents/{id}/translation-check", apiWithCSRF(state, apiConfirmTranslation(state)))
	api.Post("/documents/{id}/translations/create", apiWithCSRF(state, apiCreateDocumentTranslation(state)))
	api.Post("/documents/{id}/translations/{targetId}", apiWithCSRF(state, apiLinkDocumentTranslation(state)))
	api.Delete("/documents/{id}/translations/{targetId}", apiWithCSRF(state, apiLinkDocumentTranslation(state)))
	api.Post("/documents/{id}/rename", apiWithCSRF(state, apiRenameDocument(state)))
	api.Post("/documents/{id}/lock", apiWithCSRF(state, apiLockDocument(state)))
	api.Post("/documents/{id}/move", apiWithCSRF(state, apiMoveDocument(state)))
	api.Post("/documents/{id}/copy", apiWithCSRF(state, apiCopyDocument(state)))
	api.Post("/documents/reorder", apiWithCSRF(state, apiReorderDocuments(state)))
	api.Put("/sites/{id}", apiWithCSRF(state, apiUpdateSiteRoot(state)))
	api.Post("/sites", apiWithCSRF(state, apiCreateSite(state)))
	api.Delete("/documents/{id}", apiWithCSRF(state, apiDeleteDocument(state)))
	api.Get("/assets", apiListAssets(state))
	registerShareLinks(api, state)
	api.Get("/assets/grid", apiAssetGrid(state))
	api.Post("/assets", apiWithCSRF(state, apiCreateAsset(state)))
	api.Post("/assets/upload", apiWithCSRF(state, apiUploadAsset(state)))
	api.Get("/assets/chunks", apiAssetChunkStatus(state))
	api.Post("/assets/chunks", apiWithCSRF(state, apiAssetChunkUpload(state)))
	api.Delete("/assets/chunks", apiWithCSRF(state, apiAssetChunkDelete(state)))
	api.Post("/assets/{id}/replace", apiWithCSRF(state, apiReplaceAsset(state)))
	api.Get("/assets/{id}", apiGetAsset(state))
	api.Get("/assets/{id}/content", apiAssetContent(state))
	api.Get("/assets/{id}/embedded-metadata", apiAssetEmbeddedMetadata(state))
	api.Get("/assets/{id}/versions", apiAssetVersions(state))
	api.Delete("/assets/{id}/versions/{version}", apiWithCSRF(state, apiDeleteVersion(state, state.Assets.DeleteVersion)))
	api.Get("/assets/{id}/versions/{version}/content", apiAssetVersionContent(state))
	api.Post("/assets/{id}/versions/{version}/restore", apiWithCSRF(state, apiRestoreAssetVersion(state)))
	api.Put("/assets/{id}/metadata", apiWithCSRF(state, apiUpdateAssetMetadata(state)))
	api.Delete("/assets/{id}", apiWithCSRF(state, apiDeleteAsset(state)))
	api.Get("/assets/{id}/thumb/{config}", apiAssetThumb(state))
	api.Delete("/assets/{id}/thumbnails", apiWithCSRF(state, apiClearAssetThumbnails(state)))
	api.Post("/assets/{id}/share", apiWithCSRF(state, apiShareAsset(state)))
	api.Get("/assets/{id}/download", apiAssetDownloadVariant(state))
	api.Post("/assets/{id}/edit", apiWithCSRF(state, apiEditAssetImage(state)))
	api.Get("/thumbnails", apiListThumbnailConfigs(state))
	api.Post("/thumbnails", apiWithCSRF(state, apiCreateThumbnailConfig(state)))
	api.Put("/thumbnails/{id}", apiWithCSRF(state, apiUpdateThumbnailConfig(state)))
	api.Delete("/thumbnails/{id}", apiWithCSRF(state, apiDeleteThumbnailConfig(state)))
	api.Post("/thumbnails/rebuild", apiWithCSRF(state, apiRebuildThumbnails(state)))
	api.Get("/video-thumbnails", apiListVideoThumbnailConfigs(state))
	api.Post("/video-thumbnails", apiWithCSRF(state, apiCreateVideoThumbnailConfig(state)))
	api.Put("/video-thumbnails/{id}", apiWithCSRF(state, apiUpdateVideoThumbnailConfig(state)))
	api.Delete("/video-thumbnails/{id}", apiWithCSRF(state, apiDeleteVideoThumbnailConfig(state)))
	api.Get("/assets/{id}/video-renditions/{config}", apiListAssetVideoRenditions(state))
	api.Post("/assets/{id}/video-renditions/{config}/render", apiWithCSRF(state, apiRenderAssetVideo(state)))
	api.Get("/assets/{id}/video/{config}", apiAssetVideoRendition(state))
	api.Get("/assets/{id}/video-poster/{config}", apiAssetVideoPoster(state))
	api.Post("/assets/{id}/rename", apiWithCSRF(state, apiRenameAsset(state)))
	api.Post("/assets/{id}/lock", apiWithCSRF(state, apiLockAsset(state)))
	api.Post("/assets/{id}/move", apiWithCSRF(state, apiMoveAsset(state)))
	api.Post("/assets/reorder", apiWithCSRF(state, apiReorderAssets(state)))
	api.Post("/assets/{id}/copy", apiWithCSRF(state, apiCopyAsset(state)))
	api.Get("/fieldtypes", apiFieldTypes(state))
	api.Get("/languages", apiListLanguages(state))
	api.Get("/settings", apiSettingsCatalog(state))
	api.Get("/maintenance", apiMaintenance(state))
	api.Put("/maintenance", apiWithCSRF(state, apiSaveMaintenance(state)))
	api.Get("/settings/storage", func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.IsAdmin {
			respondError(w, r, core.ErrForbidden)
			return
		}
		report, err := state.StorageReport(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, report)
	})
	api.Put("/settings/{key}", apiWithCSRF(state, apiUpdateSetting(state)))
	api.Get("/translations", apiListTranslations(state))
	api.Get("/translations/export", apiExportTranslations(state))
	api.Post("/translations/import", apiWithCSRF(state, apiImportTranslations(state)))
	api.Post("/translations/catalogs", apiWithCSRF(state, apiInstallTranslationCatalogs(state)))
	api.Get("/translations/catalogs", apiTranslationCatalogs(state))
	api.Post("/translations", apiWithCSRF(state, apiUpsertTranslation(state)))
	api.Delete("/translations/{key}", apiWithCSRF(state, apiDeleteTranslation(state)))
	api.Delete("/translations", apiWithCSRF(state, apiDeleteTranslation(state)))
	api.Get("/users", apiListUsers(state))
	api.Post("/users", apiWithCSRF(state, apiCreateUser(state)))
	api.Put("/users/{id}", apiWithCSRF(state, apiUpdateUser(state)))
	api.Post("/users/{id}/password", apiWithCSRF(state, apiResetUserPassword(state)))
	api.Get("/users/{id}/twofa", apiUserTwoFA(state))
	api.Post("/users/{id}/twofa/reset", apiWithCSRF(state, apiResetUserTwoFA(state)))
	api.Post("/languages", apiWithCSRF(state, apiCreateLanguage(state)))
	api.Put("/languages/{code}", apiWithCSRF(state, apiUpdateLanguage(state)))
	api.Delete("/languages/{code}", apiWithCSRF(state, apiDeleteLanguage(state)))
	api.Put("/objects/{id}", apiWithCSRF(state, apiSaveObject(state)))
	api.Patch("/objects/{id}", apiWithCSRF(state, apiPatchObject(state)))
	api.Post("/objects/{id}/publish", apiWithCSRF(state, apiPublishObject(state)))
	api.Post("/objects/{id}/unpublish", apiWithCSRF(state, apiUnpublishObject(state)))
	api.Post("/objects/{id}/restore", apiWithCSRF(state, apiRestoreObject(state)))
	api.Delete("/objects/{id}", apiWithCSRF(state, apiDeleteObject(state)))
	api.Post("/objects/{id}/rename", apiWithCSRF(state, apiRenameObject(state)))
	api.Post("/objects/{id}/lock", apiWithCSRF(state, apiLockObject(state)))
	api.Post("/objects/{id}/move", apiWithCSRF(state, apiMoveObject(state)))
	api.Post("/objects/{id}/copy", apiWithCSRF(state, apiCopyObject(state)))
	api.Post("/objects/reorder", apiWithCSRF(state, apiReorderObjects(state)))
	return api
}

// apiWithCSRF validates the X-CSRF-Token header for mutating requests.
func apiWithCSRF(state *service.AppState, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		expected := state.Sessions.GetString(r.Context(), sessionCSRF)
		provided := r.Header.Get("X-CSRF-Token")
		if expected == "" || subtle.ConstantTimeCompare([]byte(expected), []byte(provided)) != 1 {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "CSRF token is missing or invalid.", nil)
			return
		}
		next(w, r)
	}
}

// sessionAccess reloads the session user's CURRENT access (roles
// and active/password state included); ok is false when the session
// is gone, the user is missing/deactivated, or the password stamp
// no longer matches (password changed elsewhere). It writes no
// response — long-lived handlers (event stream) poll it to drop
// stale rights.
func sessionAccess(state *service.AppState, r *http.Request) (int64, core.UserAccess, bool) {
	if !state.Sessions.Exists(r.Context(), sessionUserID) {
		return 0, core.UserAccess{}, false
	}
	userID := state.Sessions.GetInt64(r.Context(), sessionUserID)
	access, err := state.Auth.Access(r.Context(), userID)
	if err != nil {
		return 0, core.UserAccess{}, false
	}
	// The password stamp evicts every session of a user whose password
	// changed (self change or admin reset).
	if stamp := state.Sessions.GetString(r.Context(), sessionPasswordStamp); stamp != "" {
		current, hashErr := state.Auth.PasswordHashOf(r.Context(), userID)
		if hashErr != nil || current != stamp {
			_ = state.Sessions.Destroy(r.Context())
			return 0, core.UserAccess{}, false
		}
	}
	return userID, access, true
}

// apiUser loads the session user; ok is false after writing the response.
func apiUser(state *service.AppState, w http.ResponseWriter, r *http.Request) (int64, core.UserAccess, bool) {
	// A missing row (deleted or deactivated user) ends the session
	// instead of leaking a 404/500.
	userID, access, ok := sessionAccess(state, r)
	if !ok {
		writeAPIError(w, r, http.StatusUnauthorized, "unauthorized", "Not signed in.", nil)
		return 0, core.UserAccess{}, false
	}
	return userID, access, true
}
