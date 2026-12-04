package admin

// Translation export/import (ReferenceCMS style): GET
// /admin/api/v1/translations/export?format=csv|xliff&language=de
// (settings.manage) and POST /admin/api/v1/translations/import
// (multipart file; the format is detected by content).

import (
	"fmt"
	"net/http"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
)

// apiExportTranslations serves the translation file download.
func apiExportTranslations(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, http.StatusForbidden, "forbidden", "Kein Recht, Übersetzungen zu exportieren.", nil)
			return
		}
		format := r.URL.Query().Get("format")
		if format == "" {
			format = "csv"
		}
		language := r.URL.Query().Get("language")
		var data []byte
		var filename string
		var contentType string
		var err error
		switch format {
		case "csv":
			data, err = state.Settings.ExportCSV(r.Context())
			filename = "tonkago-translations.csv"
			contentType = "text/csv; charset=utf-8"
		case "xliff":
			if language == "" {
				writeAPIError(w, http.StatusBadRequest, "bad_request", "xliff braucht language=.", nil)
				return
			}
			data, err = state.Settings.ExportXLIFF(r.Context(), language)
			filename = fmt.Sprintf("tonkago-translations-%s.xlf", language)
			contentType = "application/x-xliff+xml; charset=utf-8"
		default:
			writeAPIError(w, http.StatusBadRequest, "bad_request", "format muss csv oder xliff sein.", nil)
			return
		}
		if err != nil {
			respondError(w, r, err)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	}
}

// apiImportTranslations reads a multipart file (field "file"),
// detects csv/xliff by content and upserts the rows.
func apiImportTranslations(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, http.StatusForbidden, "forbidden", "Kein Recht, Übersetzungen zu importieren.", nil)
			return
		}
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("Multipart-Formular mit Feld file erwartet: %v", err), nil)
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Feld file fehlt.", nil)
			return
		}
		defer func() { _ = file.Close() }()
		data := make([]byte, 0, 4096)
		buffer := make([]byte, 4096)
		for {
			read, err := file.Read(buffer)
			data = append(data, buffer[:read]...)
			if err != nil || read == 0 {
				break
			}
		}
		var rows []core.Translation
		switch service.DetectTranslationFormat(data) {
		case "xliff":
			rows, err = service.ParseTranslationXLIFF(data)
		default:
			rows, err = service.ParseTranslationCSV(data)
		}
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", err.Error(), nil)
			return
		}
		imported, skipped, err := state.Settings.ImportTranslations(r.Context(), access, rows)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"imported": imported, "skipped": skipped})
	}
}
