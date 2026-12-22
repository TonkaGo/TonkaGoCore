package admin

// POST /objects/import: CSV bulk import (multipart file upload).
// Each row runs through the validated object create path; the
// response reports per-row outcomes.

import (
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"io"
	"net/http"
	"strconv"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func apiImportObjects(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Objects == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Not available.", nil)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 17<<20)
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid form data.", nil)
			return
		}
		defer func() { _ = r.MultipartForm.RemoveAll() }()
		classKey := r.FormValue("class")
		if classKey == "" {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "class is missing.", nil)
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "file is missing.", nil)
			return
		}
		defer func() { _ = file.Close() }()
		content, err := io.ReadAll(io.LimitReader(file, 16<<20))
		if err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid file.", nil)
			return
		}
		var parentID *int64
		if raw := r.FormValue("parent_id"); raw != "" {
			parsed, parseErr := strconv.ParseInt(raw, 10, 64)
			if parseErr != nil || parsed < 1 {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid parent_id.", nil)
				return
			}
			parentID = &parsed
		}
		rows, err := service.ParseObjectImportCSV(content)
		if err != nil {
			respondError(w, r, err)
			return
		}
		results, err := state.Objects.ImportObjects(r.Context(), access, userID, classKey, parentID, rows)
		if err != nil {
			respondError(w, r, err)
			return
		}
		created, updated, failed := 0, 0, 0
		for i, result := range results {
			if result.Error != "" {
				results[i].Error = localize(r, result.Error)
				failed++
			} else if result.Action == "updated" {
				updated++
			} else {
				created++
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"results": results,
			"created": created,
			"updated": updated,
			"failed":  failed,
		})
	}
}

func apiExportObjects(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Objects == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Not available.", nil)
			return
		}
		var request struct {
			Class      string               `json:"class"`
			Query      string               `json:"q"`
			Published  *bool                `json:"published"`
			ParentID   int64                `json:"parent_id"`
			Columns    []string             `json:"columns"`
			TagID      int64                `json:"tag"`
			Conditions []core.GridCondition `json:"conditions"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		filter := core.ObjectGridFilter{
			ClassKey: request.Class, Query: request.Query,
			Published: request.Published, ParentID: request.ParentID,
			TagID: request.TagID, Conditions: request.Conditions,
		}
		content, err := state.Objects.ExportObjectsCSV(r.Context(), access, filter, request.Columns)
		if err != nil {
			respondError(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="objekte-export.csv"`)
		_, _ = w.Write([]byte(content))
	}
}
