package admin

// Redirects API: CRUD under /redirects (editor style route aliases).
// Every operation — including list and export — needs
// settings.manage: the full redirect table (including inactive
// rows) is configuration, not content any logged-in user may read.

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// redirectMap serializes a redirect with snake_case API fields.
func redirectMap(redirect *store.Redirect) map[string]any {
	var expiresAt any
	if redirect.ExpiresAt.Valid {
		expiresAt = redirect.ExpiresAt.Time.UTC().Format(time.RFC3339)
	}
	return map[string]any{
		"id":             redirect.ID,
		"site_id":        redirect.SiteID,
		"source":         redirect.Source,
		"target":         redirect.Target,
		"status_code":    redirect.StatusCode,
		"source_type":    redirect.SourceType,
		"target_site_id": redirect.TargetSiteID,
		"priority":       redirect.Priority,
		"is_regex":       redirect.IsRegex,
		"passthrough":    redirect.Passthrough,
		"active":         redirect.Active,
		"expires_at":     expiresAt,
		"created_at":     redirect.CreatedAt.Time.Format(time.RFC3339),
		"updated_at":     redirect.UpdatedAt.Time.Format(time.RFC3339),
	}
}

// apiListRedirects returns every redirect ordered by source.
func apiListRedirects(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "No permission.", nil)
			return
		}
		redirects, err := state.Redirects.List(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(redirects))
		for index := range redirects {
			rows = append(rows, redirectMap(&redirects[index]))
		}
		writeJSON(w, http.StatusOK, map[string]any{"redirects": rows})
	}
}

// redirectBody is the shared create/update payload (source
// types, cross-site target, priority, regex, passthrough,
// active flag, expiry).
type redirectBody struct {
	SiteID       *int64  `json:"site_id"`
	Source       string  `json:"source"`
	Target       string  `json:"target"`
	StatusCode   int     `json:"status_code"`
	SourceType   string  `json:"source_type"`
	TargetSiteID *int64  `json:"target_site_id"`
	Priority     int     `json:"priority"`
	IsRegex      bool    `json:"is_regex"`
	Passthrough  bool    `json:"passthrough"`
	Active       *bool   `json:"active"`
	ExpiresAt    *string `json:"expires_at"`
}

// isLocalRedirectTarget reports whether a redirect target stays on
// this site: an absolute local path or an absolute http(s) URL — no
// scheme-less host, no protocol-relative "//", no backslash/control
// trickery. Anything else would turn the public redirect into an
// open redirect.
func isLocalRedirectTarget(target string) bool {
	if target == "" || strings.ContainsAny(target, "\\\r\n") {
		return false
	}
	// Local paths only: an absolute URL would make the redirect an open
	// redirect. Other sites are reached through target_site_id instead.
	if target[0] != '/' || strings.HasPrefix(target, "//") {
		return false
	}
	parsed, err := url.Parse(target)
	return err == nil && parsed.Scheme == "" && parsed.Host == ""
}

// validRedirectBody validates the payload; answers with a
// writeAPIError and false when invalid. requireSite forces a
// site-scoped source (used by the import); allowAuto keeps the
// system-reserved type when an existing auto row is edited.
func validRedirectBody(w http.ResponseWriter, r *http.Request, body redirectBody, requireSite bool, allowAuto bool) bool {
	if body.Source == "" || body.Target == "" {
		writeAPIError(w, r, http.StatusBadRequest, "bad_request", "source and target are required.", nil)
		return false
	}
	if !isLocalRedirectTarget(body.Target) {
		writeAPIError(w, r, http.StatusBadRequest, "bad_request", "target must be a local path (starting with /).", nil)
		return false
	}
	if !body.IsRegex && (requireSite || body.Source[0] != '/') {
		writeAPIError(w, r, http.StatusBadRequest, "bad_request", "source must begin with /.", nil)
		return false
	}
	if body.SourceType == "" {
		body.SourceType = "path"
	}
	// The auto type is reserved for entries the system creates on
	// document moves; editing an existing auto row keeps the type
	// (allowAuto), new rows never get it.
	if body.SourceType != "path" && body.SourceType != "uri" && (!allowAuto || body.SourceType != "auto") {
		writeAPIError(w, r, http.StatusBadRequest, "bad_request", "source_type must be path or uri.", nil)
		return false
	}
	if body.StatusCode == 0 {
		body.StatusCode = 301
	}
	if body.StatusCode != 301 && body.StatusCode != 302 && body.StatusCode != 303 &&
		body.StatusCode != 307 && body.StatusCode != 308 {
		writeAPIError(w, r, http.StatusBadRequest, "bad_request", "status_code must be 301, 302, 303, 307 or 308.", nil)
		return false
	}
	if body.Priority == 0 {
		body.Priority = 1
	}
	if body.ExpiresAt != nil && *body.ExpiresAt != "" {
		if _, err := time.Parse(time.RFC3339, *body.ExpiresAt); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "expires_at must be RFC3339.", nil)
			return false
		}
	} else {
		body.ExpiresAt = nil
	}
	return true
}

// redirectInput turns a validated body into the store input; the
// defaults live here (validRedirectBody only checks).
func redirectInput(body redirectBody) store.RedirectInput {
	sourceType := body.SourceType
	if sourceType == "" {
		sourceType = "path"
	}
	statusCode := body.StatusCode
	if statusCode == 0 {
		statusCode = 301
	}
	priority := body.Priority
	if priority == 0 {
		priority = 1
	}
	input := store.RedirectInput{
		SiteID:       body.SiteID,
		Source:       body.Source,
		Target:       body.Target,
		StatusCode:   statusCode,
		SourceType:   sourceType,
		TargetSiteID: body.TargetSiteID,
		Priority:     priority,
		IsRegex:      body.IsRegex,
		Passthrough:  body.Passthrough,
		Active:       body.Active == nil || *body.Active,
	}
	if body.ExpiresAt != nil {
		if expiry, err := time.Parse(time.RFC3339, *body.ExpiresAt); err == nil {
			input.ExpiresAt = &expiry
		}
	}
	return input
}

// apiCreateRedirect validates and stores a new redirect.
func apiCreateRedirect(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "No permission.", nil)
			return
		}
		var body redirectBody
		if err := decodeJSON(r, &body); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if !validRedirectBody(w, r, body, false, false) {
			return
		}
		created, err := state.Redirects.Create(r.Context(), redirectInput(body))
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, redirectMap(created))
	}
}

// apiUpdateRedirect changes source/target/status.
func apiUpdateRedirect(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "No permission.", nil)
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var body redirectBody
		if err := decodeJSON(r, &body); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if !validRedirectBody(w, r, body, false, true) {
			return
		}
		updated, err := state.Redirects.Update(r.Context(), id, redirectInput(body))
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, redirectMap(updated))
	}
}

// apiDeleteRedirect removes a redirect; unknown IDs stay 204.
func apiDeleteRedirect(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "No permission.", nil)
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		if err := state.Redirects.Delete(r.Context(), id); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// registerRedirectRoutes adds the redirect endpoints to the API router.
func registerRedirectRoutes(api chi.Router, state *service.AppState) {
	api.Get("/redirects", apiListRedirects(state))
	api.Post("/redirects", apiWithCSRF(state, apiCreateRedirect(state)))
	api.Put("/redirects/{id}", apiWithCSRF(state, apiUpdateRedirect(state)))
	api.Delete("/redirects/{id}", apiWithCSRF(state, apiDeleteRedirect(state)))
	api.Get("/redirects/export", apiExportRedirects(state))
	api.Post("/redirects/import", apiWithCSRF(state, apiImportRedirects(state)))
	api.Post("/redirects/cleanup", apiWithCSRF(state, apiCleanupRedirects(state)))
	registerSchemaIORoutes(api, state)
	registerWebsiteSettingRoutes(api, state)
	registerGridPrefRoutes(api, state)
	registerGridFilterRoutes(api, state)
	registerBulkRoutes(api, state)
	registerDashboardRoutes(api, state)
}

// redirectCSVHeader lists the export columns.
var redirectCSVHeader = []string{
	"id", "site_id", "source", "target", "status_code", "source_type",
	"target_site_id", "priority", "is_regex", "passthrough", "active", "expires_at",
}

// apiExportRedirects streams every redirect as CSV.
func apiExportRedirects(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "No permission.", nil)
			return
		}
		rows, err := state.Redirects.List(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=redirects.csv")
		writer := csv.NewWriter(w)
		_ = writer.Write(redirectCSVHeader)
		for index := range rows {
			row := &rows[index]
			_ = writer.Write([]string{
				strconv.FormatInt(row.ID, 10),
				idColumn(row.SiteID),
				core.CSVText(row.Source),
				core.CSVText(row.Target),
				strconv.Itoa(int(row.StatusCode)),
				row.SourceType,
				idColumn(row.TargetSiteID),
				strconv.Itoa(int(row.Priority)),
				boolColumn(row.IsRegex),
				boolColumn(row.Passthrough),
				boolColumn(row.Active),
				timeColumn(row.ExpiresAt),
			})
		}
		writer.Flush()
	}
}

// apiImportRedirects reads the CSV dialect: rows with an id update
// that row (when still free), rows without create new ones.
func apiImportRedirects(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "No permission.", nil)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
		reader := csv.NewReader(r.Body)
		reader.FieldsPerRecord = len(redirectCSVHeader)
		header, err := reader.Read()
		if err != nil || len(header) == 0 || header[0] != "id" {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "CSV cannot be read (check the columns).", nil)
			return
		}
		imported, skipped := 0, 0
		for {
			record, err := reader.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", fmt.Sprintf("CSV line %d is unreadable.", imported+skipped+1), nil)
				return
			}
			body, rowID, parseErr := redirectFromCSV(record)
			if parseErr != nil {
				skipped++
				continue
			}
			if !validRedirectBody(w, r, body, false, rowID > 0) {
				return
			}
			if _, _, err := state.Redirects.Import(r.Context(), redirectInput(body), rowID); err != nil {
				skipped++
				continue
			}
			imported++
		}
		writeJSON(w, http.StatusOK, map[string]any{"imported": imported, "skipped": skipped})
	}
}

// apiCleanupRedirects deletes active redirects past their expiry.
func apiCleanupRedirects(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionSettingsManage) {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "No permission.", nil)
			return
		}
		removed, err := state.Redirects.DeleteExpired(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"removed": removed})
	}
}

// redirectFromCSV parses one record into a body + explicit id (0 when
// the id column is empty → create).
func redirectFromCSV(record []string) (redirectBody, int64, error) {
	id := int64(0)
	if record[0] != "" {
		parsed, err := strconv.ParseInt(record[0], 10, 64)
		if err != nil {
			return redirectBody{}, 0, err
		}
		id = parsed
	}
	intAt := func(index int) int {
		value, _ := strconv.Atoi(strings.TrimSpace(record[index]))
		return value
	}
	boolAt := func(index int) bool {
		value := strings.TrimSpace(record[index])
		return strings.EqualFold(value, "true") || value == "1"
	}
	body := redirectBody{
		Source:      core.CSVValue(strings.TrimSpace(record[2])),
		Target:      core.CSVValue(strings.TrimSpace(record[3])),
		StatusCode:  intAt(4),
		SourceType:  strings.TrimSpace(record[5]),
		Priority:    intAt(7),
		IsRegex:     boolAt(8),
		Passthrough: boolAt(9),
		Active:      &[]bool{boolAt(10)}[0],
	}
	if record[1] != "" {
		if siteID, err := strconv.ParseInt(record[1], 10, 64); err == nil && siteID > 0 {
			body.SiteID = &siteID
		}
	}
	if record[6] != "" {
		if targetSiteID, err := strconv.ParseInt(record[6], 10, 64); err == nil && targetSiteID > 0 {
			body.TargetSiteID = &targetSiteID
		}
	}
	if record[11] != "" {
		if _, err := time.Parse(time.RFC3339, strings.TrimSpace(record[11])); err == nil {
			expiry := strings.TrimSpace(record[11])
			body.ExpiresAt = &expiry
		}
	}
	return body, id, nil
}

// idColumn renders an optional id for the CSV.
func idColumn(value *int64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatInt(*value, 10)
}

// boolColumn renders a boolean for the CSV.
func boolColumn(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

// timeColumn renders an optional timestamp for the CSV.
func timeColumn(value pgtype.Timestamptz) string {
	if !value.Valid {
		return ""
	}
	return value.Time.UTC().Format(time.RFC3339)
}
