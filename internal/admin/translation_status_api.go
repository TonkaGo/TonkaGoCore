package admin

import (
	"net/http"
	"strconv"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// apiTranslationStatus lists missing, unchecked and outdated translations
// (filters: status, language, document_id).
func apiTranslationStatus(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		query := r.URL.Query()
		filter := service.TranslationFilter{Status: query.Get("status"), Language: query.Get("language")}
		if raw := query.Get("document_id"); raw != "" {
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || id < 1 {
				respondError(w, r, core.ErrInvalid)
				return
			}
			filter.DocumentID = id
		}
		overview, err := state.TranslationStatus.Overview(r.Context(), access, filter)
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(overview.Rows))
		for _, row := range overview.Rows {
			rows = append(rows, map[string]any{
				"source_id": row.SourceID, "source_path": row.SourcePath, "source_language": row.SourceLanguage, "source_hash": row.SourceHash,
				"source_changed_at": row.SourceChangedAt, "type": row.Type, "language": row.Language, "status": row.Status,
				"document_id": row.DocumentID, "path": row.Path, "published": row.Published, "checked_at": row.CheckedAt, "checked_by": row.CheckedBy,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"rows": rows, "truncated": overview.Truncated, "counts": overview.Counts, "languages": overview.Languages,
		})
	}
}

// apiConfirmTranslation marks a translation as up to date (can_save):
// body {source_hash}, the source state that the user has seen.
func apiConfirmTranslation(state *service.AppState) http.HandlerFunc {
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
			SourceHash string `json:"source_hash"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if err := state.TranslationStatus.Confirm(r.Context(), access, id, request.SourceHash); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// apiDocumentVersionData returns the content of one version for the
// comparison in the Studio (can_view).
func apiDocumentVersionData(state *service.AppState) http.HandlerFunc {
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
		_, editables, err := state.Documents.VersionEditables(r.Context(), access, id, number)
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(editables))
		for _, editable := range editables {
			rows = append(rows, map[string]any{"name": editable.Name, "type": editable.Type, "data": editable.Data})
		}
		writeJSON(w, http.StatusOK, map[string]any{"number": number, "editables": rows})
	}
}
