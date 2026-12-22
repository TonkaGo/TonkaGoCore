package admin

// Rename and lock endpoints for the object and asset trees.

import (
	"encoding/json"
	"net/http"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func apiRenameObject(state *service.AppState) http.HandlerFunc {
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
			Key string `json:"key"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		object, err := state.Objects.Rename(r.Context(), access, id, request.Key)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":   object.ID,
			"key":  object.Key,
			"path": object.Path,
		})
	}
}

func apiLockObject(state *service.AppState) http.HandlerFunc {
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
			Locked bool `json:"locked"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		object, err := state.Objects.SetLocked(r.Context(), access, id, request.Locked)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":     object.ID,
			"locked": object.Locked,
		})
	}
}

func apiMoveObject(state *service.AppState) http.HandlerFunc {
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
			ParentID *int64 `json:"parent_id"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		object, err := state.Objects.Move(r.Context(), access, id, request.ParentID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":   object.ID,
			"path": object.Path,
		})
	}
}

// apiReorderObjects changes the order of a complete sibling list without
// changing any object's parent.
func apiReorderObjects(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			ParentID *int64  `json:"parent_id"`
			IDs      []int64 `json:"ids"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if err := state.Objects.Reorder(r.Context(), access, request.ParentID, request.IDs); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// apiReorderDocuments writes the sibling order of one parent's
// children (drag & drop sorting).
func apiReorderDocuments(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			ParentID *int64  `json:"parent_id"`
			IDs      []int64 `json:"ids"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if err := state.Documents.Reorder(r.Context(), access, request.ParentID, request.IDs); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// apiMoveDocument moves a document below a new parent (drag & drop).
func apiMoveDocument(state *service.AppState) http.HandlerFunc {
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
			ParentID *int64 `json:"parent_id"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		before, err := state.Documents.Get(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		document, err := state.Documents.MoveDocument(r.Context(), access, id, request.ParentID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		createAutoRedirect(r.Context(), state, before, &document)
		followReferences(r.Context(), state, document.ID, true)
		writeJSON(w, http.StatusOK, map[string]any{
			"id":   document.ID,
			"path": document.Path,
		})
	}
}

// apiUpdateSiteRoot stores the site definition (root document, domains,
// error page, redirect + localized error pages) — the "Zur Startseite
// umwandeln" modal.
func apiUpdateSiteRoot(state *service.AppState) http.HandlerFunc {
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
			RootDocumentID         json.RawMessage   `json:"root_document_id"`
			Domains                []string          `json:"domains"`
			ErrorDocumentID        json.RawMessage   `json:"error_document_id"`
			RedirectToMainDomain   *bool             `json:"redirect_to_main_domain"`
			ErrorDocuments         *map[string]int64 `json:"error_documents"`
			IsDefault              *bool             `json:"is_default"`
			RedirectUnknownDomains *bool             `json:"redirect_unknown_domains"`
			MailFrom               *string           `json:"mail_from"`
			MailProfile            *string           `json:"mail_profile"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		var errorDocumentID *int64
		if len(request.ErrorDocumentID) > 0 && string(request.ErrorDocumentID) != "null" {
			if err := json.Unmarshal(request.ErrorDocumentID, &errorDocumentID); err != nil {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid error_document_id.", nil)
				return
			}
		}
		var rootDocumentID *int64
		if len(request.RootDocumentID) > 0 && string(request.RootDocumentID) != "null" {
			if err := json.Unmarshal(request.RootDocumentID, &rootDocumentID); err != nil {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid root_document_id.", nil)
				return
			}
		}
		update := service.SiteUpdate{
			RootDocumentID:         rootDocumentID,
			ClearRootDocument:      string(request.RootDocumentID) == "null",
			ErrorDocumentID:        errorDocumentID,
			ClearErrorDocument:     string(request.ErrorDocumentID) == "null",
			RedirectToMainDomain:   request.RedirectToMainDomain,
			IsDefault:              request.IsDefault,
			RedirectUnknownDomains: request.RedirectUnknownDomains,
			MailFrom:               request.MailFrom,
			ErrorDocuments:         nil,
		}
		if request.Domains != nil {
			update.Domains = &request.Domains
		}
		if request.ErrorDocuments != nil {
			update.ErrorDocuments = *request.ErrorDocuments
		}
		if request.MailProfile != nil {
			if err := state.Mails.CheckSiteProfile(r.Context(), id, *request.MailProfile, access); err != nil {
				respondError(w, r, err)
				return
			}
			update.MailProfile = request.MailProfile
		}
		site, err := state.Documents.UpdateSite(r.Context(), access, id, update)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":                       site.ID,
			"key":                      site.Key,
			"name":                     site.Name,
			"default_language":         site.DefaultLanguage,
			"root_document_id":         site.RootDocumentID,
			"is_default":               site.IsDefault,
			"domains":                  site.Domains,
			"error_document_id":        site.ErrorDocumentID,
			"redirect_to_main_domain":  site.RedirectToMainDomain,
			"redirect_unknown_domains": site.RedirectUnknownDomains,
			"mail_from":                site.MailFrom,
			"mail_profile":             site.MailProfile,
			"error_documents":          site.ErrorDocuments,
		})
	}
}

func apiCreateSite(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			RootDocumentID         int64            `json:"root_document_id"`
			Domains                []string         `json:"domains"`
			ErrorDocumentID        *int64           `json:"error_document_id"`
			RedirectToMainDomain   *bool            `json:"redirect_to_main_domain"`
			ErrorDocuments         map[string]int64 `json:"error_documents"`
			IsDefault              *bool            `json:"is_default"`
			RedirectUnknownDomains *bool            `json:"redirect_unknown_domains"`
			MailFrom               *string          `json:"mail_from"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		site, err := state.Documents.CreateSite(r.Context(), access, request.RootDocumentID, service.SiteUpdate{
			Domains: &request.Domains, ErrorDocumentID: request.ErrorDocumentID,
			RedirectToMainDomain: request.RedirectToMainDomain, ErrorDocuments: request.ErrorDocuments,
			IsDefault: request.IsDefault, RedirectUnknownDomains: request.RedirectUnknownDomains,
			MailFrom: request.MailFrom,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": site.ID})
	}
}

func apiRenameAsset(state *service.AppState) http.HandlerFunc {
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
			Filename string `json:"filename"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		asset, err := state.Assets.Rename(r.Context(), access, id, request.Filename)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":       asset.ID,
			"filename": asset.Filename,
			"path":     asset.Path,
		})
	}
}

func apiLockAsset(state *service.AppState) http.HandlerFunc {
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
			Locked  bool `json:"locked"`
			Subtree bool `json:"subtree,omitempty"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if request.Subtree {
			count, err := state.Assets.SetLockedSubtree(r.Context(), access, id, request.Locked)
			if err != nil {
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"locked": request.Locked, "subtree": true, "count": count})
			return
		}
		asset, err := state.Assets.SetLocked(r.Context(), access, id, request.Locked)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":     asset.ID,
			"locked": asset.Locked,
		})
	}
}

// apiCopyDocument duplicates a document (with its subtree) below
// the given parent; the clipboard paste target in the studio.
func apiCopyDocument(state *service.AppState) http.HandlerFunc {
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
			ParentID *int64 `json:"parent_id"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		document, err := state.Documents.Copy(r.Context(), access, userID, id, request.ParentID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":   document.ID,
			"path": document.Path,
		})
	}
}

// apiCopyAsset duplicates an asset (with its subtree) below the
// given parent.
func apiCopyAsset(state *service.AppState) http.HandlerFunc {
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
			ParentID *int64 `json:"parent_id"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		asset, err := state.Assets.Copy(r.Context(), access, userID, id, request.ParentID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":   asset.ID,
			"path": asset.Path,
		})
	}
}

// apiCopyObject duplicates an object (with its subtree) below the
// given parent.
func apiCopyObject(state *service.AppState) http.HandlerFunc {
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
			ParentID *int64 `json:"parent_id"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		object, err := state.Objects.Copy(r.Context(), access, userID, id, request.ParentID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":   object.ID,
			"path": object.Path,
		})
	}
}

// apiReorderAssets writes the sibling order of one folder's children
// (drag & drop sorting; gallery sequence).
func apiReorderAssets(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			ParentID *int64  `json:"parent_id"`
			IDs      []int64 `json:"ids"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if err := state.Assets.Reorder(r.Context(), access, request.ParentID, request.IDs); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func apiMoveAsset(state *service.AppState) http.HandlerFunc {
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
			ParentID *int64 `json:"parent_id"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		asset, err := state.Assets.Move(r.Context(), access, id, request.ParentID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":   asset.ID,
			"path": asset.Path,
		})
	}
}
