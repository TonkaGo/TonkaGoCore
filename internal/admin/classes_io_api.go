package admin

// Class definition import/export (editor-style bulk export of one
// class as JSON): GET /classes/{id}/export downloads {key, name,
// group_name, definition}; POST /classes/import creates or updates a
// class from that shape (classes.manage).

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"strconv"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// apiExportClass serves the class definition as a JSON download.
func apiExportClass(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionClassesManage) {
			writeAPIError(w, http.StatusForbidden, "forbidden", "Kein Recht, Klassen zu exportieren.", nil)
			return
		}
		id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
		if err != nil || id < 1 {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "id muss eine positive Zahl sein.", nil)
			return
		}
		class, err := state.Classes.Get(r.Context(), id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if class == nil {
			writeAPIError(w, http.StatusNotFound, "not_found", "Nicht gefunden.", nil)
			return
		}
		payload := map[string]any{
			"kind":       "tonkago.class",
			"version":    1,
			"key":        class.Key,
			"name":       class.Name,
			"group_name": class.GroupName,
			"icon":       class.Icon,
			"definition": json.RawMessage(class.Definition),
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition",
			`attachment; filename="class-`+class.Key+`.json"`)
		_ = json.NewEncoder(w).Encode(payload)
	}
}

// apiImportClass creates (unknown key) or updates (known key) a class
// from an exported definition.
func apiImportClass(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionClassesManage) {
			writeAPIError(w, http.StatusForbidden, "forbidden", "Kein Recht, Klassen zu importieren.", nil)
			return
		}
		var request struct {
			Kind            string          `json:"kind"`
			Key             string          `json:"key"`
			Name            string          `json:"name"`
			GroupName       string          `json:"group_name"`
			Icon            *string         `json:"icon"`
			Definition      json.RawMessage `json:"definition"`
			ConfirmDataLoss bool            `json:"confirm_data_loss"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		if request.Kind != "" && request.Kind != "tonkago.class" {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "kind muss tonkago.class sein.", nil)
			return
		}
		if request.Name == "" || len(request.Definition) == 0 {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "name und definition sind erforderlich.", nil)
			return
		}
		// Unknown key: create (key optional — derived from the name by
		// the service). Known key: update with the data-loss protocol.
		existing, err := state.Classes.ByKey(r.Context(), request.Key)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if existing == nil {
			class, err := state.Classes.Create(r.Context(), access, request.Key, request.Name, request.Definition)
			if err != nil {
				respondError(w, r, err)
				return
			}
			if request.GroupName != "" {
				if _, err := state.Classes.UpdateIdentity(r.Context(), access, class.ID, request.Name, request.GroupName); err != nil {
					respondError(w, r, err)
					return
				}
			}
			if request.Icon != nil {
				if _, err := state.Classes.SetIcon(r.Context(), access, class.ID, *request.Icon); err != nil {
					respondError(w, r, err)
					return
				}
			}
			writeJSON(w, http.StatusCreated, map[string]any{"imported": true, "id": class.ID, "key": class.Key})
			return
		}
		// The import resolves by key; the name of the payload is only a
		// display label for the imported definition.
		class, err := state.Classes.Update(r.Context(), access, existing.ID, request.Definition, request.ConfirmDataLoss)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if request.GroupName != "" && request.GroupName != existing.GroupName {
			if _, err := state.Classes.UpdateIdentity(r.Context(), access, existing.ID, request.Name, request.GroupName); err != nil {
				respondError(w, r, err)
				return
			}
		}
		if request.Icon != nil {
			if _, err := state.Classes.SetIcon(r.Context(), access, existing.ID, *request.Icon); err != nil {
				respondError(w, r, err)
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"imported": true, "id": class.ID, "key": class.Key})
	}
}

// registerClassIORoutes adds the import/export endpoints.
func registerClassIORoutes(api chi.Router, state *service.AppState) {
	api.Get("/classes/{id}/export", apiExportClass(state))
	api.Post("/classes/import", apiWithCSRF(state, apiImportClass(state)))
}
