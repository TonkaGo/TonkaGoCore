package admin

// JSON API of the studio (ARCHITECTURE.md §14): /admin/api/v1. Handlers
// contain no business logic; they decode requests, call the services and
// map domain errors onto the API error envelope.

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/core/fields"
	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/service"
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

func writeAPIError(w http.ResponseWriter, status int, code, message string, fieldErrors map[string][]string) {
	envelope := apiError{}
	envelope.Error.Code = code
	envelope.Error.Message = message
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
		return http.StatusForbidden, "forbidden", "Keine Berechtigung dafür.", nil
	case errors.Is(err, core.ErrNotFound):
		return http.StatusNotFound, "not_found", "Nicht gefunden.", nil
	case errors.Is(err, core.ErrConflict):
		// Conflicts carry the domain detail (e.g. a stale newsletter
		// fingerprint); the sentinel prefix stays stripped.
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
		return http.StatusUnauthorized, "invalid_credentials", "Ungültige Zugangsdaten.", nil
	case errors.As(err, new(*service.RateLockedError)):
		// Same generic message: an attacker learns nothing about the lock.
		return http.StatusUnauthorized, "invalid_credentials", "Ungültige Zugangsdaten.", nil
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
	writeAPIError(w, status, code, message, fieldErrors)
}

// respondDataLoss answers 422 with the error envelope and the field
// change analysis as extra keys so the UI can present the warnings.
func respondDataLoss(w http.ResponseWriter, r *http.Request, warning *service.DataLossWarning) {
	envelope := apiError{}
	envelope.Error.Code = "data_loss"
	envelope.Error.Message = warning.Message
	writeExtraJSON(w, http.StatusUnprocessableEntity, map[string]any{
		"error": envelope.Error,
	}, map[string]any{
		"changes": warning.Changes,
		"reasons": warning.Reasons,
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
func apiRouter(state *service.AppState, templates *render.TemplateEngine, plugins ...PluginRegistration) chi.Router {
	api := chi.NewRouter()
	api.Get("/plugins", func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		// Plugins with manifest permissions are only visible to users
		// who hold them (admins see everything); the route guard applies
		// the same check at request time.
		payload := make([]PluginRegistration, 0, len(plugins))
		for _, plugin := range plugins {
			if !access.HasAllPermissions(plugin.Permissions) {
				continue
			}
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
	registerTemplateRoutes(api, state, templates)
	registerRecycleRoutes(api, state)
	registerZipRoutes(api, state)
	registerRoleRoutes(api, state, plugins...)
	registerWorkflowRoutes(api, state)
	registerRedirectRoutes(api, state)
	registerScheduleRoutes(api, state)
	registerEditLockRoutes(api, state)
	registerEmailRoutes(api, state)
	registerNewsletterRoutes(api, state)
	api.Post("/cache/clear", apiWithCSRF(state, apiClearCache(state)))
	api.Get("/jobs", apiListJobs(state))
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
	api.Get("/classifications", apiListClassifications(state))
	api.Post("/classifications/groups", apiWithCSRF(state, apiCreateClassificationGroup(state)))
	api.Put("/classifications/groups/{id}", apiWithCSRF(state, apiUpdateClassificationGroup(state)))
	api.Delete("/classifications/groups/{id}", apiWithCSRF(state, apiDeleteClassificationGroup(state)))
	api.Post("/classifications/groups/{id}/keys", apiWithCSRF(state, apiCreateClassificationKey(state)))
	api.Put("/classifications/keys/{id}", apiWithCSRF(state, apiUpdateClassificationKey(state)))
	api.Delete("/classifications/keys/{id}", apiWithCSRF(state, apiDeleteClassificationKey(state)))
	api.Post("/classifications/groups/{id}/assign", apiWithCSRF(state, apiAssignClassification(state)))
	api.Post("/classifications/groups/{id}/unassign", apiWithCSRF(state, apiUnassignClassification(state)))
	api.Get("/objects/{id}", apiGetObject(state))
	api.Get("/objects/{id}/versions/{version}", apiObjectVersionData(state))
	api.Get("/search", apiSearch(state))
	api.Get("/documents", apiListDocuments(state))
	api.Get("/documents/grid", apiDocumentGrid(state))
	api.Get("/documents/sites", apiListDocumentSites(state))
	api.Get("/documents/bricks", apiBrickTypes(state))
	api.Get("/documents/areas", apiDocumentAreas(state))
	api.Get("/bricks", apiBrickTypes(state))
	api.Get("/editables", apiEditableTypes(state))
	api.Get("/wysiwyg/styles", apiWysiwygStyles(state))
	api.Post("/extensions/reload", apiWithCSRF(state, apiReloadExtensions(state)))
	api.Post("/documents", apiWithCSRF(state, apiCreateDocument(state)))
	api.Get("/documents/{id}", apiGetDocument(state))
	api.Get("/documents/{id}/preview", apiDocumentPreview(state, templates))
	api.Post("/documents/{id}/brick-preview", apiWithCSRF(state, apiBrickPreview(state)))
	api.Put("/documents/{id}/settings", apiWithCSRF(state, apiUpdateDocumentSettings(state)))
	api.Post("/documents/{id}/publish", apiWithCSRF(state, apiPublishDocument(state)))
	api.Post("/documents/{id}/unpublish", apiWithCSRF(state, apiUnpublishDocument(state)))
	api.Post("/documents/{id}/save", apiWithCSRF(state, apiSaveDocument(state)))
	api.Put("/documents/{id}/draft", apiWithCSRF(state, apiPutDocumentDraft(state)))
	api.Get("/documents/{id}/draft", apiGetDocumentDraft(state))
	api.Delete("/documents/{id}/draft", apiWithCSRF(state, apiDeleteDocumentDraft(state)))
	api.Get("/documents/{id}/versions", apiDocumentVersions(state))
	api.Get("/documents/{id}/versions/{version}/preview", apiDocumentVersionPreview(state, templates))
	api.Post("/documents/{id}/versions/{version}/publish", apiWithCSRF(state, apiPublishDocumentVersion(state)))
	api.Post("/documents/{id}/restore", apiWithCSRF(state, apiRestoreDocumentVersion(state)))
	api.Post("/documents/{id}/convert", apiWithCSRF(state, apiConvertDocument(state)))
	api.Get("/documents/{id}/translations", apiDocumentTranslations(state))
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
	api.Get("/assets/grid", apiAssetGrid(state))
	api.Post("/assets", apiWithCSRF(state, apiCreateAsset(state)))
	api.Post("/assets/upload", apiWithCSRF(state, apiUploadAsset(state)))
	api.Get("/assets/chunks", apiAssetChunkStatus(state))
	api.Post("/assets/chunks", apiWithCSRF(state, apiAssetChunkUpload(state)))
	api.Delete("/assets/chunks", apiWithCSRF(state, apiAssetChunkDelete(state)))
	api.Post("/assets/{id}/replace", apiWithCSRF(state, apiReplaceAsset(state)))
	api.Get("/assets/{id}", apiGetAsset(state))
	api.Get("/assets/{id}/content", apiAssetContent(state))
	api.Get("/assets/{id}/versions", apiAssetVersions(state))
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
			writeAPIError(w, http.StatusForbidden, "forbidden", "CSRF-Token fehlt oder ist ungültig.", nil)
			return
		}
		next(w, r)
	}
}

// apiUser loads the session user; ok is false after writing the response.
func apiUser(state *service.AppState, w http.ResponseWriter, r *http.Request) (int64, core.UserAccess, bool) {
	if !state.Sessions.Exists(r.Context(), sessionUserID) {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "Nicht eingeloggt.", nil)
		return 0, core.UserAccess{}, false
	}
	userID := state.Sessions.GetInt64(r.Context(), sessionUserID)
	access, err := state.Auth.Access(r.Context(), userID)
	if err != nil {
		// A missing row (deleted or deactivated user) ends the session
		// instead of leaking a 404/500.
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "Nicht eingeloggt.", nil)
		return 0, core.UserAccess{}, false
	}
	// The password stamp evicts every session of a user whose password
	// changed (self change or admin reset).
	if stamp := state.Sessions.GetString(r.Context(), sessionPasswordStamp); stamp != "" {
		current, hashErr := state.Auth.PasswordHashOf(r.Context(), userID)
		if hashErr != nil || current != stamp {
			_ = state.Sessions.Destroy(r.Context())
			writeAPIError(w, http.StatusUnauthorized, "unauthorized", "Nicht eingeloggt.", nil)
			return 0, core.UserAccess{}, false
		}
	}
	return userID, access, true
}

// --- auth ---

// grantedPermissions lists the caller's global permissions in
// catalog order (admins hold every catalog entry).
func grantedPermissions(access core.UserAccess) []string {
	granted := []string{}
	for _, entry := range service.RolePermissionCatalog() {
		if access.HasPermission(entry.Key) {
			granted = append(granted, entry.Key)
		}
	}
	return granted
}

// userJSON serializes the safe user fields (snake_case per API
// conventions); the password hash never leaves the backend.
func userJSON(user core.User) map[string]any {
	pinned := user.RailPinned
	if pinned == nil {
		pinned = []string{}
	}
	return map[string]any{
		"id":                      user.ID,
		"username":                user.Username,
		"email":                   user.Email,
		"display_name":            user.DisplayName,
		"language":                user.Language,
		"is_admin":                user.IsAdmin,
		"active":                  user.Active,
		"perspective":             user.Perspective,
		"rail_pinned":             pinned,
		"open_tabs":               user.OpenTabs,
		"active_tab":              user.ActiveTab,
		"persist_tabs":            user.PersistTabs,
		"twofa_email_enabled":     user.TwoFAEmailEnabled,
		"password_login_disabled": user.PasswordLoginDisabled,
	}
}

// apiSetUserPerspective stores the user's default studio area
// (self-service; admins for anyone).
func apiSetUserPerspective(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Perspective string `json:"perspective"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		if err := state.Users.SetPerspective(r.Context(), access, id, request.Perspective); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"perspective": request.Perspective})
	}
}

func apiLogin(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		var request struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		clientIP := ""
		if addr, ipErr := service.FormClientIP(r.RemoteAddr, r.Header.Values("X-Forwarded-For"), state.Config.TrustedProxies); ipErr == nil {
			clientIP = addr.String()
		}
		user, err := state.Auth.LoginWithSource(r.Context(), clientIP, request.Username, request.Password)
		if err != nil {
			respondError(w, r, err)
			return
		}
		// Second factor when configured: park the pending login and
		// let the studio continue with email code and/or passkey.
		// Without security wiring (tests) the login completes directly.
		if state.Security != nil {
			methods, methodsErr := state.Security.SecondFactorMethods(r.Context(), user)
			if methodsErr != nil {
				respondError(w, r, methodsErr)
				return
			}
			if len(methods) > 0 {
				pendingLogin(state, w, r, user, methods)
				return
			}
		}
		completeLogin(state, w, r, user)
	}
}

func apiLogout(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := state.Sessions.Destroy(r.Context()); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func apiMe(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		user, err := state.Auth.FindUser(r.Context(), userID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if user == nil {
			writeAPIError(w, http.StatusUnauthorized, "unauthorized", "Nicht eingeloggt.", nil)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"user":        userJSON(*user),
			"permissions": grantedPermissions(access),
			"csrf_token":  state.Sessions.GetString(r.Context(), sessionCSRF),
		})
	}
}

func apiUpdateOwnProfile(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Email       string `json:"email"`
			DisplayName string `json:"display_name"`
			Language    string `json:"language"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		user, err := state.Users.UpdateOwnProfile(r.Context(), userID, request.Email, request.DisplayName, request.Language)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, userJSON(user))
	}
}

// apiSetRailPinned stores the caller's pinned studio rail keys
// (admin functions and plugin/module entries, in display order).
func apiSetRailPinned(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Pinned []string `json:"pinned"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		if err := state.Users.SetRailPinned(r.Context(), access, userID, request.Pinned); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"pinned": request.Pinned})
	}
}

// apiSetOpenTabs stores the caller's persisted studio tabs (the
// workspace debounces writes; persist=false clears the stored list).
func apiSetOpenTabs(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Tabs        []core.StoredTab `json:"tabs"`
			Active      string           `json:"active"`
			PersistTabs *bool            `json:"persist_tabs"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		persist := request.PersistTabs == nil || *request.PersistTabs
		if err := state.Users.SetOpenTabs(r.Context(), access, userID, request.Tabs, request.Active, persist); err != nil {
			respondError(w, r, err)
			return
		}
		tabs := request.Tabs
		if tabs == nil {
			tabs = []core.StoredTab{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"open_tabs": tabs, "active_tab": request.Active, "persist_tabs": persist})
	}
}

func apiChangeOwnPassword(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			CurrentPassword string `json:"current_password"`
			NewPassword     string `json:"new_password"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		if err := state.Auth.ChangeOwnPassword(r.Context(), userID, request.CurrentPassword, request.NewPassword); err != nil {
			if errors.Is(err, service.ErrInvalidCredentials) || errors.As(err, new(*service.RateLockedError)) {
				writeAPIError(w, http.StatusBadRequest, "invalid_credentials", "Ungültige Zugangsdaten.", nil)
				return
			}
			respondError(w, r, err)
			return
		}
		if err := state.Sessions.RenewToken(r.Context()); err != nil {
			internalError(w, r, err)
			return
		}
		token, err := randomToken()
		if err != nil {
			internalError(w, r, err)
			return
		}
		newHash, hashErr := state.Auth.PasswordHashOf(r.Context(), userID)
		if hashErr != nil {
			internalError(w, r, hashErr)
			return
		}
		state.Sessions.Put(r.Context(), sessionPasswordStamp, newHash)
		state.Sessions.Put(r.Context(), sessionCSRF, token)
		writeJSON(w, http.StatusOK, map[string]any{"csrf_token": token})
	}
}

// --- classes ---

func classResponse(w http.ResponseWriter, r *http.Request, state *service.AppState, class core.ObjectClass, status int) {
	definition, err := service.ParsedDefinition(class)
	if err != nil {
		respondError(w, r, err)
		return
	}
	writeJSON(w, status, map[string]any{
		"id":         class.ID,
		"key":        class.Key,
		"name":       class.Name,
		"group_name": class.GroupName,
		"icon":       class.Icon,
		"definition": definition,
		"created_at": class.CreatedAt,
		"updated_at": class.UpdatedAt,
	})
}

func apiListClasses(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		classes, err := state.Classes.List(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(classes))
		for _, class := range classes {
			if !accessAllowsClass(access, class) {
				continue
			}
			definition, err := service.ParsedDefinition(class)
			if err != nil {
				respondError(w, r, err)
				return
			}
			rows = append(rows, map[string]any{
				"id":         class.ID,
				"key":        class.Key,
				"name":       class.Name,
				"group_name": class.GroupName,
				"icon":       class.Icon,
				"definition": definition,
				"created_at": class.CreatedAt,
				"updated_at": class.UpdatedAt,
			})
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func apiCreateClass(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Name       string          `json:"name"`
			Key        string          `json:"key"`
			GroupName  string          `json:"group_name"`
			Definition json.RawMessage `json:"definition"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		class, err := state.Classes.Create(r.Context(), access, request.Key, request.Name, request.Definition)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if request.GroupName != "" {
			class, err = state.Classes.UpdateIdentity(r.Context(), access, class.ID, class.Name, request.GroupName)
			if err != nil {
				respondError(w, r, err)
				return
			}
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"id":         class.ID,
			"key":        class.Key,
			"name":       class.Name,
			"created_at": class.CreatedAt,
		})
	}
}

func apiGetClass(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		class, err := state.Classes.Get(r.Context(), id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if class == nil || !accessAllowsClass(access, *class) {
			writeAPIError(w, http.StatusNotFound, "not_found", "Nicht gefunden.", nil)
			return
		}
		classResponse(w, r, state, *class, http.StatusOK)
	}
}

func apiUpdateClass(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Definition      json.RawMessage `json:"definition"`
			ConfirmDataLoss bool            `json:"confirm_data_loss"`
			Name            *string         `json:"name"`
			GroupName       *string         `json:"group_name"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		class, err := state.Classes.Update(r.Context(), access, id, request.Definition, request.ConfirmDataLoss)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if request.Name != nil || request.GroupName != nil {
			name := class.Name
			groupName := class.GroupName
			if request.Name != nil {
				name = *request.Name
			}
			if request.GroupName != nil {
				groupName = *request.GroupName
			}
			class, err = state.Classes.UpdateIdentity(r.Context(), access, id, name, groupName)
			if err != nil {
				respondError(w, r, err)
				return
			}
		}
		classResponse(w, r, state, class, http.StatusOK)
	}
}

func apiDeleteClass(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		if err := state.Classes.Delete(r.Context(), access, id); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// --- search and field types ---

func apiSearch(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		term := r.URL.Query().Get("q")
		result, err := state.Objects.Search(r.Context(), access, term)
		if err != nil {
			respondError(w, r, err)
			return
		}
		classRows := make([]map[string]any, 0, len(result.Classes))
		for _, class := range result.Classes {
			definition, err := service.ParsedDefinition(class)
			if err != nil {
				respondError(w, r, err)
				return
			}
			classRows = append(classRows, map[string]any{
				"id":         class.ID,
				"name":       class.Name,
				"definition": definition,
			})
		}
		objectRows := make([]map[string]any, 0, len(result.Objects))
		for _, object := range result.Objects {
			className := any(nil)
			if object.ClassID != nil {
				class, err := state.Classes.Get(r.Context(), *object.ClassID)
				if err != nil {
					respondError(w, r, err)
					return
				}
				if class != nil {
					className = class.Name
				}
			}
			objectRows = append(objectRows, map[string]any{
				"id":         object.ID,
				"path":       object.Path,
				"type":       object.Type,
				"class_name": className,
				"published":  object.Published,
				"updated_at": object.UpdatedAt,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"classes": classRows,
			"objects": objectRows,
		})
	}
}

func apiFieldTypes(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		types := make([]map[string]any, 0)
		for _, fieldType := range fields.FieldTypes() {
			definition, ok := fields.LookupFieldType(fieldType)
			if !ok {
				continue
			}
			types = append(types, map[string]any{
				"name":             string(fieldType),
				"label":            definition.Label,
				"group":            definition.Group,
				"editor_kind":      definition.EditorKind,
				"requires_options": definition.RequiresOptions,
			})
		}
		writeJSON(w, http.StatusOK, types)
	}
}

// --- languages ---

func languageMap(language core.Language) map[string]any {
	if language.Fallbacks == nil {
		language.Fallbacks = []string{}
	}
	return map[string]any{
		"code":         language.Code,
		"name":         language.Name,
		"is_default":   language.IsDefault,
		"active":       language.Active,
		"fallbacks":    language.Fallbacks,
		"is_mandatory": language.IsMandatory,
	}
}

func apiListLanguages(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		languages, err := state.Languages.List(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(languages))
		for _, language := range languages {
			rows = append(rows, languageMap(language))
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func apiCreateLanguage(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Code        string   `json:"code"`
			Name        string   `json:"name"`
			IsDefault   bool     `json:"is_default"`
			Active      bool     `json:"active"`
			Fallbacks   []string `json:"fallbacks"`
			IsMandatory bool     `json:"is_mandatory"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		created, err := state.Languages.Create(r.Context(), access, core.Language{
			Code:        strings.ToLower(strings.TrimSpace(request.Code)),
			Name:        request.Name,
			IsDefault:   request.IsDefault,
			Active:      request.Active,
			Fallbacks:   request.Fallbacks,
			IsMandatory: request.IsMandatory,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, languageMap(created))
	}
}

func apiUpdateLanguage(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		code := chi.URLParam(r, "code")
		var request struct {
			Name        string   `json:"name"`
			IsDefault   bool     `json:"is_default"`
			Active      bool     `json:"active"`
			Fallbacks   []string `json:"fallbacks"`
			IsMandatory bool     `json:"is_mandatory"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		updated, err := state.Languages.Update(r.Context(), access, code, core.Language{
			Name:        request.Name,
			IsDefault:   request.IsDefault,
			Active:      request.Active,
			Fallbacks:   request.Fallbacks,
			IsMandatory: request.IsMandatory,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, languageMap(updated))
	}
}

func apiDeleteLanguage(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if err := state.Languages.Delete(r.Context(), access, chi.URLParam(r, "code")); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// --- settings and translations ---

func apiSettingsCatalog(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		catalog, err := state.Settings.Catalog(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		// Non-managers only receive the few catalog values the studio
		// reads for everyone (tree pager, autosave); everything else,
		// including mail.debug_to, stays reserved to settings managers.
		if !access.IsAdmin && !access.HasPermission(service.PermissionSettingsManage) {
			allowed := map[string]bool{"tree.page_size": true, "documents.autosave_enabled": true}
			rows := make([]map[string]any, 0, len(catalog))
			for _, row := range catalog {
				if key, _ := row["key"].(string); allowed[key] {
					rows = append(rows, row)
				}
			}
			catalog = rows
		}
		// The debug mail redirect shows its effective source (ENV wins
		// over the studio value); nil-safe for test states without a
		// mail service.
		if state.Mails != nil {
			if recipients, source, redirectErr := state.Mails.DebugRedirectSource(r.Context()); redirectErr == nil && len(recipients) > 0 {
				for _, row := range catalog {
					if row["key"] == "mail.debug_to" {
						row["effective_source"] = source
					}
				}
			}
		}
		writeJSON(w, http.StatusOK, catalog)
	}
}

func apiUpdateSetting(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		key := chi.URLParam(r, "key")
		var request struct {
			Value any `json:"value"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		if err := state.Settings.UpdateSetting(r.Context(), access, key, request.Value); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func apiListTranslations(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		if r.URL.Query().Get("domains") == "true" {
			translations, err := state.Settings.Translations(r.Context())
			if err != nil {
				respondError(w, r, err)
				return
			}
			domains := []string{"messages", "studio"}
			seen := map[string]bool{"messages": true, "studio": true}
			for _, row := range translations {
				if !seen[row.Domain] {
					domains = append(domains, row.Domain)
					seen[row.Domain] = true
				}
			}
			writeJSON(w, http.StatusOK, domains)
			return
		}
		domain := r.URL.Query().Get("domain")
		if domain == "" {
			domain = "messages"
		}
		if language := r.URL.Query().Get("language"); language != "" {
			translations, err := state.Settings.TranslationsByLanguage(r.Context(), language)
			if err != nil {
				respondError(w, r, err)
				return
			}
			rows := make([]map[string]any, 0, len(translations))
			for _, translation := range translations {
				if translation.Domain != domain {
					continue
				}
				rows = append(rows, map[string]any{
					"domain":   translation.Domain,
					"key":      translation.Key,
					"language": translation.Language,
					"text":     translation.Text,
				})
			}
			writeJSON(w, http.StatusOK, rows)
			return
		}
		translations, err := state.Settings.Translations(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(translations))
		for _, translation := range translations {
			if translation.Domain != domain {
				continue
			}
			rows = append(rows, map[string]any{
				"domain":   translation.Domain,
				"key":      translation.Key,
				"language": translation.Language,
				"text":     translation.Text,
			})
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func apiUpsertTranslation(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Domain   string `json:"domain"`
			Key      string `json:"key"`
			Language string `json:"language"`
			Text     string `json:"text"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		if err := state.Settings.UpsertTranslation(r.Context(), access, core.Translation{
			Domain:   request.Domain,
			Key:      request.Key,
			Language: request.Language,
			Text:     request.Text,
		}); err != nil {
			respondError(w, r, err)
			return
		}
		if state.Cache != nil {
			if err := state.Cache.InvalidateTags(r.Context(), "ssr"); err != nil {
				respondError(w, r, fmt.Errorf("translation saved but cache invalidation failed: %w", err))
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func apiDeleteTranslation(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		key := chi.URLParam(r, "key")
		if key == "" {
			key = r.URL.Query().Get("key")
		}
		// Catalog keys are managed by the shipped catalogs: they can be
		// translated but never deleted (the shipped value stays the
		// fallback).
		catalogRows, err := service.ShippedCatalogRows(state.TranslationCatalogs, state.Bricks.Types())
		if err != nil {
			respondError(w, r, err)
			return
		}
		domain := r.URL.Query().Get("domain")
		if domain == "" {
			domain = "messages"
		}
		for _, row := range catalogRows {
			if row.Domain == domain && row.Key == key {
				writeAPIError(w, http.StatusConflict, "conflict", "Katalogschlüssel können nicht gelöscht werden.", nil)
				return
			}
		}
		if err := state.Settings.DeleteTranslation(r.Context(), access, key, r.URL.Query().Get("domain")); err != nil {
			respondError(w, r, err)
			return
		}
		if state.Cache != nil {
			if err := state.Cache.InvalidateTags(r.Context(), "ssr"); err != nil {
				respondError(w, r, fmt.Errorf("translation deleted but cache invalidation failed: %w", err))
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// --- users ---

// userDTO serializes the safe user fields for the administration.
func userDTO(user core.User) map[string]any {
	return map[string]any{
		"id":           user.ID,
		"username":     user.Username,
		"email":        user.Email,
		"display_name": user.DisplayName,
		"language":     user.Language,
		"is_admin":     user.IsAdmin,
		"active":       user.Active,
		"last_login":   user.LastLoginAt,
		"created_at":   user.CreatedAt,
	}
}

func apiListUsers(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		users, err := state.Users.List(r.Context(), access)
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(users))
		for _, user := range users {
			rows = append(rows, userDTO(user))
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func apiCreateUser(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Username    string `json:"username"`
			Email       string `json:"email"`
			DisplayName string `json:"display_name"`
			Password    string `json:"password"`
			Language    string `json:"language"`
			IsAdmin     bool   `json:"is_admin"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		user, err := state.Users.Create(r.Context(), access, request.Username, request.Email, request.DisplayName, request.Password, request.Language, request.IsAdmin)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, userDTO(user))
	}
}

func apiUpdateUser(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Email       string `json:"email"`
			DisplayName string `json:"display_name"`
			Language    string `json:"language"`
			Active      bool   `json:"active"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		user, err := state.Users.Update(r.Context(), access, id, request.Email, request.DisplayName, request.Language, request.Active)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, userDTO(user))
	}
}

func apiResetUserPassword(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Password string `json:"password"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		if err := state.Users.ResetPassword(r.Context(), access, id, request.Password); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// --- objects ---

// objectMap serializes an object with snake_case API fields.
func objectMap(state *service.AppState, r *http.Request, object core.Object) (map[string]any, error) {
	className := any(nil)
	var passwordFields map[string]bool
	if object.ClassID != nil {
		class, err := state.Classes.Get(r.Context(), *object.ClassID)
		if err != nil {
			return nil, err
		}
		if class != nil {
			className = class.Name
			if definition, err := service.ParsedDefinition(*class); err == nil {
				for _, field := range definition.Fields {
					if field.FieldType == fields.FieldPassword {
						if passwordFields == nil {
							passwordFields = map[string]bool{}
						}
						passwordFields[field.Name] = true
					}
				}
			}
		}
	}
	var data json.RawMessage
	if len(object.Data) > 0 {
		data = object.Data
	} else {
		data = json.RawMessage("{}")
	}
	if len(passwordFields) > 0 {
		// Password-typed fields are write-only: never expose the
		// stored hash (or a legacy plaintext value) on reads.
		decoder := json.NewDecoder(strings.NewReader(string(data)))
		decoder.UseNumber()
		var decoded map[string]any
		if err := decoder.Decode(&decoded); err == nil {
			for name := range passwordFields {
				delete(decoded, name)
			}
			if marshaled, err := json.Marshal(decoded); err == nil {
				data = marshaled
			}
		}
	}
	return map[string]any{
		"id":             object.ID,
		"parent_id":      object.ParentID,
		"key":            object.Key,
		"path":           object.Path,
		"type":           object.Type,
		"class_id":       object.ClassID,
		"class_name":     className,
		"inherit_parent": object.InheritParent,
		"published":      object.Published,
		"data":           data,
		"sort_index":     object.SortIndex,
		"updated_at":     object.UpdatedAt,
	}, nil
}

func objectResponse(state *service.AppState, w http.ResponseWriter, r *http.Request, object core.Object, status int) {
	mapped, err := objectMap(state, r, object)
	if err != nil {
		respondError(w, r, err)
		return
	}
	writeJSON(w, status, mapped)
}

// apiID parses the {id} path parameter; garbage answers 404.
func apiID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := apiIDValue(r)
	if !ok {
		writeAPIError(w, http.StatusNotFound, "not_found", "Nicht gefunden.", nil)
		return 0, false
	}
	return id, true
}

// apiIDValue parses the {id} path parameter without writing a response.
func apiIDValue(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id < 1 {
		return 0, false
	}
	return id, true
}

func apiListObjects(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var nodes []core.Object
		if raw := r.URL.Query().Get("parent_id"); raw != "" {
			parentID, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || parentID < 1 {
				writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige parent_id.", nil)
				return
			}
			nodes, err = state.Objects.ListChildren(r.Context(), access, parentID)
			if err != nil {
				respondError(w, r, err)
				return
			}
		} else {
			var err error
			nodes, err = state.Objects.ListRoots(r.Context(), access)
			if err != nil {
				respondError(w, r, err)
				return
			}
		}
		rows := make([]map[string]any, 0, len(nodes))
		for _, node := range nodes {
			className := any(nil)
			classKey := any(nil)
			if node.ClassID != nil {
				class, err := state.Classes.Get(r.Context(), *node.ClassID)
				if err != nil {
					respondError(w, r, err)
					return
				}
				if class != nil {
					className = class.Name
					classKey = class.Key
				}
			}
			rows = append(rows, map[string]any{
				"id":             node.ID,
				"parent_id":      node.ParentID,
				"key":            node.Key,
				"path":           node.Path,
				"type":           node.Type,
				"class_id":       node.ClassID,
				"class_name":     className,
				"class_key":      classKey,
				"inherit_parent": node.InheritParent,
				"child_count":    node.ChildCount,
				"published":      node.Published,
				"updated_at":     node.UpdatedAt,
			})
		}
		_ = userID
		writeJSON(w, http.StatusOK, rows)
	}
}

func apiCreateObject(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Kind          string         `json:"kind"`
			Key           string         `json:"key"`
			ParentID      *int64         `json:"parent_id"`
			Class         string         `json:"class"`
			Data          map[string]any `json:"data"`
			SortIndex     int            `json:"sort_index"`
			InheritParent bool           `json:"inherit_parent"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		var object core.Object
		var err error
		if request.InheritParent {
			if request.Kind == core.ObjectTypeFolder || request.ParentID == nil || request.Class != "" {
				writeAPIError(w, http.StatusBadRequest, "bad_request", "Ein vererbendes Objekt benötigt ein Elternobjekt und übernimmt dessen Klasse.", nil)
				return
			}
			object, err = state.Objects.CreateInheritedObject(r.Context(), access, userID, *request.ParentID, request.Key, request.Data, request.SortIndex)
		} else if request.Kind == core.ObjectTypeFolder {
			object, err = state.Objects.CreateFolder(r.Context(), access, userID, request.ParentID, request.Key, request.SortIndex)
		} else {
			object, err = state.Objects.CreateObject(r.Context(), access, userID, request.ParentID, request.Key, request.Class, request.Data, request.SortIndex)
		}
		if err != nil {
			respondError(w, r, err)
			return
		}
		objectResponse(state, w, r, object, http.StatusCreated)
	}
}

func apiGetObject(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		object, err := state.Objects.Get(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if object == nil {
			writeAPIError(w, http.StatusNotFound, "not_found", "Nicht gefunden.", nil)
			return
		}

		var inherited *service.InheritedWorkingState
		if object.InheritParent {
			working, err := state.Objects.InheritedWorkingState(r.Context(), access, id)
			if err != nil {
				respondError(w, r, err)
				return
			}
			if !working.Object.InheritParent {
				respondError(w, r, core.ErrConflict)
				return
			}
			inherited = &working
			object = &working.Object
		}
		objectDTO, err := objectMap(state, r, *object)
		if err != nil {
			respondError(w, r, err)
			return
		}
		detail := map[string]any{"object": objectDTO}
		if inherited != nil {
			for _, field := range inherited.Definition.Fields {
				if field.FieldType == fields.FieldPassword {
					delete(inherited.Overrides, field.Name)
					delete(inherited.EffectiveData, field.Name)
					delete(inherited.ParentData, field.Name)
				}
			}
			detail["inheritance"] = map[string]any{
				"overrides":      inherited.Overrides,
				"effective_data": inherited.EffectiveData,
				"parent_data":    inherited.ParentData,
				"origins":        inherited.Origins,
				"base_version":   inherited.BaseVersion,
			}
		}
		if object.Type == core.ObjectTypeObject && object.ClassID != nil {
			class, err := state.Classes.Get(r.Context(), *object.ClassID)
			if err != nil {
				respondError(w, r, err)
				return
			}
			if class != nil {
				detail["class_name"] = class.Name
				if inherited != nil {
					detail["class_definition"] = inherited.Definition
				} else {
					definition, err := service.ParsedDefinition(*class)
					if err != nil {
						respondError(w, r, err)
						return
					}
					detail["class_definition"] = definition
				}
			}
		}
		history, err := state.Objects.History(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		versions := make([]map[string]any, 0, len(history))
		for _, version := range history {
			versions = append(versions, map[string]any{
				"number":         version.Number,
				"kind":           version.Kind,
				"note":           version.Note,
				"restored_from":  version.RestoredFrom,
				"schema_version": version.SchemaVersion,
				"pinned":         version.Pinned,
				"created_at":     version.CreatedAt,
				"user_id":        version.UserID,
				"actor_kind":     version.ActorKind,
			})
		}
		detail["versions"] = versions
		writeJSON(w, http.StatusOK, detail)
	}
}

// apiObjectVersionData returns one version's snapshot data for the
// version-history field preview (view right enforced by the service).
func apiObjectVersionData(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		number, ok := apiVersionNumber(w, r)
		if !ok {
			return
		}
		data, err := state.Objects.VersionData(r.Context(), access, id, number)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"number": number, "data": data})
	}
}

func apiSaveObject(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Data        map[string]any  `json:"data"`
			BaseVersion int             `json:"base_version"`
			Note        *string         `json:"note"`
			Overrides   *map[string]any `json:"overrides"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		var result core.ObjectVersionResult
		var err error
		if request.Overrides != nil {
			if request.Data != nil || request.BaseVersion <= 0 {
				writeAPIError(w, http.StatusBadRequest, "bad_request", "Überschreibungen benötigen eine Basisversion und dürfen nicht mit data kombiniert werden.", nil)
				return
			}
			result, err = state.Objects.SaveInheritedObject(r.Context(), access, userID, id, *request.Overrides, request.BaseVersion, request.Note)
		} else {
			result, err = state.Objects.Save(r.Context(), access, userID, id, request.Data, request.BaseVersion, request.Note)
		}
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"version":           result.Version,
			"skipped_duplicate": result.SkippedDuplicate,
		})
	}
}

func apiPublishObject(state *service.AppState) http.HandlerFunc {
	return apiStatusAction(state, func(s *service.AppState, ctx requestContext) (core.ObjectVersionResult, error) {
		return s.Objects.Publish(ctx.Ctx, ctx.Access, ctx.UserID, ctx.ID, ctx.BaseVersion)
	})
}

func apiUnpublishObject(state *service.AppState) http.HandlerFunc {
	return apiStatusAction(state, func(s *service.AppState, ctx requestContext) (core.ObjectVersionResult, error) {
		return s.Objects.Unpublish(ctx.Ctx, ctx.Access, ctx.UserID, ctx.ID, ctx.BaseVersion)
	})
}

type requestContext struct {
	Ctx         context.Context
	Access      core.UserAccess
	UserID      int64
	ID          int64
	BaseVersion int
}

func apiStatusAction(state *service.AppState, action func(*service.AppState, requestContext) (core.ObjectVersionResult, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			BaseVersion int `json:"base_version"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		result, err := action(state, requestContext{
			Ctx: r.Context(), Access: access, UserID: userID, ID: id, BaseVersion: request.BaseVersion,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"version":           result.Version,
			"skipped_duplicate": result.SkippedDuplicate,
		})
	}
}

func apiRestoreObject(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Number int `json:"number"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		result, err := state.Objects.Restore(r.Context(), access, userID, id, request.Number)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"version":           result.Version,
			"skipped_duplicate": result.SkippedDuplicate,
		})
	}
}

func apiDeleteObject(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		object, err := state.Objects.Get(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if object == nil {
			respondError(w, r, core.ErrNotFound)
			return
		}
		deleteWithDependencies(state, w, r, core.ElementKindObject, id, object.Path, access, func() error {
			return state.Objects.DeleteForced(r.Context(), access, id)
		})
	}
}

// --- helpers ---
