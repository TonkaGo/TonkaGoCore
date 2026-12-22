package admin

// Quantity value endpoints (Mengenwerte):
// GET/POST/PUT/DELETE /quantity-values plus CSV export/import
// for the bulk dialogs. Administration with classes.manage.

import (
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

type quantityValueRequest struct {
	ID           string  `json:"id"`
	Abbreviation string  `json:"abbreviation"`
	Name         string  `json:"name"`
	BaseUnit     string  `json:"base_unit"`
	Factor       float64 `json:"factor"`
	Offset       float64 `json:"offset"`
	Converter    string  `json:"converter"`
}

func (req quantityValueRequest) toUnit(id string) store.QuantityValue {
	if id != "" {
		req.ID = id
	}
	return store.QuantityValue{
		ID: req.ID, Abbreviation: req.Abbreviation, Name: req.Name,
		BaseUnit: req.BaseUnit, Factor: req.Factor, Offset: req.Offset, Converter: req.Converter,
	}
}

func quantityValueMap(unit store.QuantityValue) map[string]any {
	return map[string]any{
		"id": unit.ID, "abbreviation": unit.Abbreviation, "name": unit.Name,
		"base_unit": unit.BaseUnit, "factor": unit.Factor, "offset": unit.Offset,
		"converter": unit.Converter, "updated_at": unit.UpdatedAt,
	}
}

// apiListQuantityValues lists all units.
func apiListQuantityValues(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.QuantityValues == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Quantity values are not enabled.", nil)
			return
		}
		units, err := state.QuantityValues.List(r.Context(), access)
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(units))
		for _, unit := range units {
			rows = append(rows, quantityValueMap(unit))
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// apiSaveQuantityValue creates (POST) or updates (PUT {id}).
func apiSaveQuantityValue(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.QuantityValues == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Quantity values are not enabled.", nil)
			return
		}
		var request quantityValueRequest
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if r.Method == http.MethodPost {
			unit, err := state.QuantityValues.Create(r.Context(), access, request.toUnit(""))
			if err != nil {
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusCreated, quantityValueMap(unit))
			return
		}
		id := chi.URLParam(r, "id")
		if id == "" {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "id is missing.", nil)
			return
		}
		unit, err := state.QuantityValues.Update(r.Context(), access, request.toUnit(id))
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, quantityValueMap(unit))
	}
}

// apiDeleteQuantityValue removes a unit.
func apiDeleteQuantityValue(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.QuantityValues == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Quantity values are not enabled.", nil)
			return
		}
		id := chi.URLParam(r, "id")
		if id == "" {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "id is missing.", nil)
			return
		}
		if err := state.QuantityValues.Delete(r.Context(), access, id); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// apiExportQuantityValues downloads all units as CSV.
func apiExportQuantityValues(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.QuantityValues == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Quantity values are not enabled.", nil)
			return
		}
		content, err := state.QuantityValues.ExportCSV(r.Context(), access)
		if err != nil {
			respondError(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="quantity-values.csv"`)
		_, _ = io.WriteString(w, content)
	}
}

// apiImportQuantityValues upserts units from a CSV body.
func apiImportQuantityValues(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.QuantityValues == nil {
			writeAPIError(w, r, http.StatusNotImplemented, "unavailable", "Quantity values are not enabled.", nil)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
		if err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid body.", nil)
			return
		}
		count, err := state.QuantityValues.ImportCSV(r.Context(), access, string(body))
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"imported": count})
	}
}

// registerQuantityValueRoutes adds the endpoints.
func registerQuantityValueRoutes(api chi.Router, state *service.AppState) {
	api.Get("/quantity-values", apiListQuantityValues(state))
	api.Get("/quantity-values/export", apiExportQuantityValues(state))
	api.Post("/quantity-values/import", apiWithCSRF(state, apiImportQuantityValues(state)))
	api.Post("/quantity-values", apiWithCSRF(state, apiSaveQuantityValue(state)))
	api.Put("/quantity-values/{id}", apiWithCSRF(state, apiSaveQuantityValue(state)))
	api.Delete("/quantity-values/{id}", apiWithCSRF(state, apiDeleteQuantityValue(state)))
}
