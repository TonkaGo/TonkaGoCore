package admin

// Translation export/import (editor-style): GET
// /admin/api/v1/translations/export?format=csv|xliff&language=de
// (settings.manage) and POST /admin/api/v1/translations/import
// (multipart file; the format is detected by content).

import (
	"fmt"
	"io"
	"net/http"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// apiExportTranslations serves the translation file download.
func apiExportTranslations(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "No permission to export translations.", nil)
			return
		}
		format := r.URL.Query().Get("format")
		if format == "" {
			format = "csv"
		}
		language := r.URL.Query().Get("language")
		domain := r.URL.Query().Get("domain")
		var data []byte
		var filename string
		var contentType string
		var err error
		switch format {
		case "csv":
			data, err = state.Settings.ExportCSV(r.Context(), domain)
			filename = "tonkago-translations.csv"
			contentType = "text/csv; charset=utf-8"
		case "xliff":
			if language == "" {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", "xliff requires language=.", nil)
				return
			}
			data, err = state.Settings.ExportXLIFF(r.Context(), language, domain)
			filename = fmt.Sprintf("tonkago-translations-%s.xlf", language)
			contentType = "application/x-xliff+xml; charset=utf-8"
		default:
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "format must be csv or xliff.", nil)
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
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "No permission to import translations.", nil)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", fmt.Sprintf("Multipart form with field file expected: %v", err), nil)
			return
		}
		defer func() { _ = r.MultipartForm.RemoveAll() }()
		file, _, err := r.FormFile("file")
		if err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "The file field is missing.", nil)
			return
		}
		defer func() { _ = file.Close() }()
		data, err := io.ReadAll(file)
		if err != nil {
			respondError(w, r, fmt.Errorf("read translation file: %w", err))
			return
		}
		var rows []core.Translation
		switch service.DetectTranslationFormat(data) {
		case "xliff":
			rows, err = service.ParseTranslationXLIFF(data)
		default:
			rows, err = service.ParseTranslationCSV(data)
		}
		if err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", err.Error(), nil)
			return
		}
		domain := r.URL.Query().Get("domain")
		if domain == "" {
			domain = "messages"
		}
		for i := range rows {
			if rows[i].Domain != "" && rows[i].Domain != domain {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", "The file belongs to another translation domain.", nil)
				return
			}
			rows[i].Domain = domain
		}
		imported, skipped, err := state.Settings.ImportTranslations(r.Context(), access, rows)
		if imported > 0 && state.Cache != nil {
			if cacheErr := state.Cache.InvalidateTags(r.Context(), "ssr"); cacheErr != nil {
				respondError(w, r, fmt.Errorf("translations partially imported; cache invalidation failed: %w", cacheErr))
				return
			}
		}
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"imported": imported, "skipped": skipped})
	}
}

// apiTranslationCatalogs lists the shipped catalog rows; the grid uses
// them to mark catalog keys and to show the shipped fallback text for
// empty cells.
func apiTranslationCatalogs(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		rows, err := service.ShippedCatalogRows(state.TranslationCatalogs, state.Bricks.Types())
		if err != nil {
			respondError(w, r, err)
			return
		}
		payload := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			payload = append(payload, map[string]any{
				"domain":   row.Domain,
				"key":      row.Key,
				"language": row.Language,
				"text":     row.Text,
			})
		}
		writeJSON(w, http.StatusOK, payload)
	}
}

// apiInstallTranslationCatalogs reinstalls the shipped catalogs (core,
// bundles, bricks); overwrite=true replaces existing catalog texts.
func apiInstallTranslationCatalogs(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "No permission to install catalogs.", nil)
			return
		}
		overwrite := r.URL.Query().Get("overwrite") == "true"
		rows := state.TranslationCatalogs
		brickRows, err := service.BrickTranslationRows(state.Bricks.Types())
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows = append(append([]core.Translation{}, rows...), brickRows...)
		installed, err := state.Settings.InstallCatalog(r.Context(), rows, overwrite)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"installed": installed})
	}
}
