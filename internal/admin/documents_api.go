package admin

// JSON API of the documents (ARCHITECTURE.md §5.3, §14, Phase 4).

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
)

func documentMap(document core.Document) map[string]any {
	return map[string]any{
		"id":               document.ID,
		"site_id":          document.SiteID,
		"parent_id":        document.ParentID,
		"key":              document.Key,
		"path":             document.Path,
		"type":             document.Type,
		"template":         document.Template,
		"language":         document.Language,
		"published":        document.Published,
		"locked":           document.Locked,
		"seo_title":        document.SeoTitle,
		"nav_name":         document.NavName,
		"link_target":      document.LinkTarget,
		"link_document_id": document.LinkDocumentID,
		"link_asset_id":    document.LinkAssetID,
		"email_subject":    document.EmailSubject,
		"email_from":       document.EmailFrom,
		"email_to":         document.EmailTo,
		"email_reply_to":   document.EmailReplyTo,
		"child_count":      document.ChildCount,
		"updated_at":       document.UpdatedAt,
	}
}

func apiListDocuments(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var nodes []core.Document
		var err error
		if raw := r.URL.Query().Get("parent_id"); raw != "" {
			parentID, parseErr := parseIDString(raw)
			if parseErr != nil {
				writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige parent_id.", nil)
				return
			}
			nodes, err = state.Documents.ListChildren(r.Context(), access, parentID)
		} else {
			nodes, err = state.Documents.ListRoots(r.Context(), access)
		}
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(nodes))
		for _, node := range nodes {
			rows = append(rows, documentMap(node))
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func apiListDocumentSites(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		sites, err := state.Documents.ListSites(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		defaultSite, err := state.Documents.DefaultSite(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(sites))
		for _, site := range sites {
			rows = append(rows, map[string]any{
				"id":                       site.ID,
				"key":                      site.Key,
				"name":                     site.Name,
				"default_language":         site.DefaultLanguage,
				"root_document_id":         site.RootDocumentID,
				"is_default":               site.IsDefault,
				"is_effective_default":     defaultSite != nil && defaultSite.ID == site.ID,
				"domains":                  site.Domains,
				"error_document_id":        site.ErrorDocumentID,
				"redirect_to_main_domain":  site.RedirectToMainDomain,
				"redirect_unknown_domains": site.RedirectUnknownDomains,
				"error_documents":          site.ErrorDocuments,
			})
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func apiCreateDocument(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			SiteID    int64  `json:"site_id"`
			ParentID  *int64 `json:"parent_id"`
			Key       string `json:"key"`
			Type      string `json:"type"`
			Template  string `json:"template"`
			Language  string `json:"language"`
			SortIndex int    `json:"sort_index"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		document, err := state.Documents.Create(r.Context(), access, userID, core.NewDocument{
			SiteID:    request.SiteID,
			ParentID:  request.ParentID,
			Key:       request.Key,
			Type:      request.Type,
			Template:  request.Template,
			Language:  request.Language,
			SortIndex: request.SortIndex,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, documentMap(document))
	}
}

func apiGetDocument(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		document, err := state.Documents.Get(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if document == nil {
			writeAPIError(w, http.StatusNotFound, "not_found", "Nicht gefunden.", nil)
			return
		}
		editables, err := state.Documents.Editables(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if document.Type == core.DocumentTypeEmail {
			draft, err := state.Documents.ListEditablesDraft(r.Context(), access, id)
			if err != nil {
				respondError(w, r, err)
				return
			}
			if len(draft) > 0 {
				editables = draft
			}
		}
		editableRows := make([]map[string]any, 0, len(editables))
		for _, editable := range editables {
			editableRows = append(editableRows, map[string]any{
				"name": editable.Name,
				"type": editable.Type,
				"data": json.RawMessage(editable.Data),
			})
		}
		payload := documentMap(*document)
		payload["editables"] = editableRows
		writeJSON(w, http.StatusOK, payload)
	}
}

func apiBrickTypes(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		writeJSON(w, http.StatusOK, state.Bricks.Types())
	}
}

// apiEditableTypes lists the registered editable types (the core set
// plus data/editables extensions).
func apiEditableTypes(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		writeJSON(w, http.StatusOK, state.Editables.Types())
	}
}

// apiReloadExtensions rescans the extension folders on disk (settings.
// manage): new brick/editable folders are picked up without restart.
func apiReloadExtensions(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, http.StatusForbidden, "forbidden", "Kein Recht, Erweiterungen neu zu laden.", nil)
			return
		}
		if err := state.Bricks.Reload(state.Config.BricksDir); err != nil {
			respondError(w, r, err)
			return
		}
		if err := state.Editables.Reload(state.Config.EditablesDir); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"bricks":    len(state.Bricks.Types()),
			"editables": len(state.Editables.Types()),
		})
	}
}

func apiDocumentAreas(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		template := r.URL.Query().Get("template")
		if template == "" {
			template = "site/pages/default.html"
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"template": template,
			"areas":    service.TemplateAreas(template),
		})
	}
}

func apiSaveDocument(state *service.AppState) http.HandlerFunc {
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
			Editables []struct {
				Name string          `json:"name"`
				Type string          `json:"type"`
				Data json.RawMessage `json:"data"`
			} `json:"editables"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		editables := make([]core.DocumentEditable, 0, len(request.Editables))
		for _, editable := range request.Editables {
			editables = append(editables, core.DocumentEditable{
				Name: editable.Name,
				Type: editable.Type,
				Data: editable.Data,
			})
		}
		version, err := state.Documents.SaveEditables(r.Context(), access, userID, id, editables)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"version": version})
	}
}

// apiConvertDocument changes the document type (can_save).
func apiConvertDocument(state *service.AppState) http.HandlerFunc {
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
			Type string `json:"type"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		document, err := state.Documents.Convert(r.Context(), access, userID, id, request.Type)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, documentMap(document))
	}
}

// apiDocumentTranslations lists the translation group members.
func apiDocumentTranslations(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		documents, err := state.Documents.Translations(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(documents))
		for _, document := range documents {
			rows = append(rows, documentMap(document))
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// apiLinkDocumentTranslation links (POST) or unlinks (DELETE) a
// translation.
func apiLinkDocumentTranslation(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		targetID, err := strconv.ParseInt(chi.URLParam(r, "targetId"), 10, 64)
		if err != nil || targetID < 1 {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "targetId muss eine positive Zahl sein.", nil)
			return
		}
		if r.Method == http.MethodPost {
			if err := state.Documents.LinkTranslation(r.Context(), access, id, targetID); err != nil {
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
			return
		}
		if err := state.Documents.UnlinkTranslation(r.Context(), access, targetID); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// apiDocumentVersions lists the version history of a document (can_view).
func apiDocumentVersions(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		versions, err := state.Documents.History(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(versions))
		for _, version := range versions {
			rows = append(rows, map[string]any{
				"number":        version.Number,
				"kind":          version.Kind,
				"note":          version.Note,
				"restored_from": version.RestoredFrom,
				"content_hash":  version.ContentHash,
				"created_at":    version.CreatedAt,
			})
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// apiRestoreDocumentVersion loads an old version into the working draft
// (can_save): body {version: number}.
func apiRestoreDocumentVersion(state *service.AppState) http.HandlerFunc {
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
			Version int `json:"version"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		if request.Version < 1 {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "version muss eine positive Zahl sein.", nil)
			return
		}
		version, err := state.Documents.RestoreVersion(r.Context(), access, userID, id, request.Version)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"version": version})
	}
}

func apiUpdateDocumentSettings(state *service.AppState) http.HandlerFunc {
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
			Template       string `json:"template"`
			Language       string `json:"language"`
			SeoTitle       string `json:"seo_title"`
			SeoDescription string `json:"seo_description"`
			SeoCanonical   string `json:"seo_canonical"`
			SeoRobots      string `json:"seo_robots"`
			NavName        string `json:"nav_name"`
			NavTitle       string `json:"nav_title"`
			NavHidden      bool   `json:"nav_hidden"`
			LinkTarget     string `json:"link_target"`
			LinkDocumentID *int64 `json:"link_document_id"`
			LinkAssetID    *int64 `json:"link_asset_id"`
			EmailSubject   string `json:"email_subject"`
			EmailFrom      string `json:"email_from"`
			EmailTo        string `json:"email_to"`
			EmailReplyTo   string `json:"email_reply_to"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		document, err := state.Documents.UpdateSettings(r.Context(), access, id, core.Document{
			Template:       request.Template,
			Language:       request.Language,
			SeoTitle:       request.SeoTitle,
			SeoDescription: request.SeoDescription,
			SeoCanonical:   request.SeoCanonical,
			SeoRobots:      request.SeoRobots,
			NavName:        request.NavName,
			NavTitle:       request.NavTitle,
			NavHidden:      request.NavHidden,
			LinkTarget:     request.LinkTarget,
			LinkDocumentID: request.LinkDocumentID,
			LinkAssetID:    request.LinkAssetID,
			EmailSubject:   request.EmailSubject,
			EmailFrom:      request.EmailFrom,
			EmailTo:        request.EmailTo,
			EmailReplyTo:   request.EmailReplyTo,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, documentMap(document))
	}
}

func apiPublishDocument(state *service.AppState) http.HandlerFunc {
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
			Editables []struct {
				Name string          `json:"name"`
				Type string          `json:"type"`
				Data json.RawMessage `json:"data"`
			} `json:"editables"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		editables := make([]core.DocumentEditable, 0, len(request.Editables))
		for _, editable := range request.Editables {
			editables = append(editables, core.DocumentEditable{
				Name: editable.Name,
				Type: editable.Type,
				Data: editable.Data,
			})
		}
		version, err := state.Documents.Publish(r.Context(), access, userID, id, editables)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"version": version})
	}
}

func apiRenameDocument(state *service.AppState) http.HandlerFunc {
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
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		document, err := state.Documents.Rename(r.Context(), access, id, request.Key)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":   document.ID,
			"key":  document.Key,
			"path": document.Path,
		})
	}
}

func apiLockDocument(state *service.AppState) http.HandlerFunc {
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
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		document, err := state.Documents.SetLocked(r.Context(), access, id, request.Locked)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":     document.ID,
			"locked": document.Locked,
		})
	}
}

func apiDeleteDocument(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		document, err := state.Documents.Get(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if document != nil && !guardDependencies(state, w, r, core.ElementKindDocument, id, document.Path) {
			return
		}
		if err := state.Documents.Delete(r.Context(), access, id); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
