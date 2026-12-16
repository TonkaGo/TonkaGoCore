package admin

// Schema bundle export/import: one JSON document carrying classes,
// field collections, select option lists and quantity values — the
// editor-style mass transfer (select entries, export the bundle,
// import it into another installation). Single-entry round-trips live
// in classes_io_api.go, fieldcollections_io_api.go and
// selectoptions_io_api.go; quantity values also ship CSV.

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/tonkago/tonkago/internal/service"
)

// apiExportSchemaBundle builds the bundle for the requested entries.
// Body: {"classes": ["key", ...], "fieldcollections": [...],
// "selectoptions": [...], "quantityvalues": true}. Unknown keys are
// skipped and reported.
func apiExportSchemaBundle(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionClassesManage) {
			writeAPIError(w, http.StatusForbidden, "forbidden", "Kein Recht, Klassen zu exportieren.", nil)
			return
		}
		var request struct {
			Classes          []string `json:"classes"`
			FieldCollections []string `json:"fieldcollections"`
			SelectOptions    []string `json:"selectoptions"`
			QuantityValues   bool     `json:"quantityvalues"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}

		bundle := map[string]any{
			"kind":    "tonkago.schema-bundle",
			"version": 1,
		}
		missing := map[string][]string{}

		classRows := make([]map[string]any, 0, len(request.Classes))
		for _, key := range request.Classes {
			class, err := state.Classes.ByKey(r.Context(), key)
			if err != nil {
				respondError(w, r, err)
				return
			}
			if class == nil {
				missing["classes"] = append(missing["classes"], key)
				continue
			}
			var definition json.RawMessage
			_ = json.Unmarshal(class.Definition, &definition)
			classRows = append(classRows, map[string]any{
				"key":        class.Key,
				"name":       class.Name,
				"group_name": class.GroupName,
				"icon":       class.Icon,
				"definition": definition,
			})
		}
		bundle["classes"] = classRows

		collectionRows := make([]map[string]any, 0, len(request.FieldCollections))
		for _, key := range request.FieldCollections {
			collection, err := state.FieldCollections.Get(r.Context(), access, key)
			if err != nil {
				respondError(w, r, err)
				return
			}
			if collection == nil {
				missing["fieldcollections"] = append(missing["fieldcollections"], key)
				continue
			}
			var fields json.RawMessage
			_ = json.Unmarshal(collection.Fields, &fields)
			collectionRows = append(collectionRows, map[string]any{
				"key":        collection.Key,
				"title":      collection.Title,
				"group_name": collection.GroupName,
				"icon":       collection.Icon,
				"fields":     fields,
			})
		}
		bundle["fieldcollections"] = collectionRows

		optionRows := make([]map[string]any, 0, len(request.SelectOptions))
		for _, key := range request.SelectOptions {
			option, err := state.SelectOptions.Get(r.Context(), access, key)
			if err != nil {
				respondError(w, r, err)
				return
			}
			if option == nil {
				missing["selectoptions"] = append(missing["selectoptions"], key)
				continue
			}
			var options json.RawMessage
			_ = json.Unmarshal(option.Options, &options)
			var sourceFilter any
			if len(option.SourceFilter) > 0 {
				_ = json.Unmarshal(option.SourceFilter, &sourceFilter)
			}
			optionRows = append(optionRows, map[string]any{
				"key":             option.Key,
				"title":           option.Title,
				"group_name":      option.GroupName,
				"admin_only":      option.AdminOnly,
				"options":         options,
				"source_class_key": option.SourceClassKey,
				"source_field":    option.SourceField,
				"source_filter":   sourceFilter,
			})
		}
		bundle["selectoptions"] = optionRows

		if request.QuantityValues && state.QuantityValues != nil {
			values, err := state.QuantityValues.List(r.Context(), access)
			if err != nil {
				respondError(w, r, err)
				return
			}
			valueRows := make([]map[string]any, 0, len(values))
			for _, value := range values {
				valueRows = append(valueRows, map[string]any{
					"id":           value.ID,
					"abbreviation": value.Abbreviation,
					"name":         value.Name,
					"base_unit":    value.BaseUnit,
					"factor":       value.Factor,
					"offset":       value.Offset,
					"converter":    value.Converter,
				})
			}
			bundle["quantityvalues"] = valueRows
		} else {
			bundle["quantityvalues"] = []any{}
		}

		bundle["missing"] = missing
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="schema-bundle.json"`)
		_ = json.NewEncoder(w).Encode(bundle)
	}
}

// apiImportSchemaBundle imports a bundle: every section is created
// (unknown key) or updated (known key). Class updates need
// confirm_data_loss, like the single-class import.
func apiImportSchemaBundle(state *service.AppState) http.HandlerFunc {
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
			Kind              string             `json:"kind"`
			ConfirmDataLoss   bool               `json:"confirm_data_loss"`
			Classes           []classBundleEntry  `json:"classes"`
			FieldCollections  []collectionBundleEntry `json:"fieldcollections"`
			SelectOptions     []optionBundleEntry `json:"selectoptions"`
			QuantityValues    []quantityBundleEntry   `json:"quantityvalues"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		if request.Kind != "" && request.Kind != "tonkago.schema-bundle" {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "kind muss tonkago.schema-bundle sein.", nil)
			return
		}

		counts := map[string]int{}
		var firstError error
		fail := func(section string, err error) {
			if firstError == nil {
				firstError = err
			}
			counts[section+"_skipped"]++
		}

		for _, entry := range request.Classes {
			definition, err := json.Marshal(entry.Definition)
			if err != nil {
				fail("classes", err)
				continue
			}
			existing, err := state.Classes.ByKey(r.Context(), entry.Key)
			if err != nil {
				fail("classes", err)
				continue
			}
			if existing == nil {
				class, err := state.Classes.Create(r.Context(), access, entry.Key, entry.Name, definition)
				if err != nil {
					fail("classes", err)
					continue
				}
				if entry.GroupName != "" {
					_, _ = state.Classes.UpdateIdentity(r.Context(), access, class.ID, entry.Name, entry.GroupName)
				}
				if entry.Icon != nil && *entry.Icon != "" {
					_, _ = state.Classes.SetIcon(r.Context(), access, class.ID, *entry.Icon)
				}
				counts["classes_created"]++
				continue
			}
			if _, err := state.Classes.Update(r.Context(), access, existing.ID, definition, request.ConfirmDataLoss); err != nil {
				fail("classes", err)
				continue
			}
			if entry.GroupName != "" && entry.GroupName != existing.GroupName {
				_, _ = state.Classes.UpdateIdentity(r.Context(), access, existing.ID, entry.Name, entry.GroupName)
			}
			if entry.Icon != nil && *entry.Icon != "" {
				_, _ = state.Classes.SetIcon(r.Context(), access, existing.ID, *entry.Icon)
			}
			counts["classes_updated"]++
		}

		for _, entry := range request.FieldCollections {
			fields, err := json.Marshal(entry.Fields)
			if err != nil {
				fail("fieldcollections", err)
				continue
			}
			existing, err := state.FieldCollections.Get(r.Context(), access, entry.Key)
			if err != nil {
				fail("fieldcollections", err)
				continue
			}
			if existing == nil {
				if _, err := state.FieldCollections.Create(r.Context(), access, entry.Key, entry.Title, entry.GroupName, entry.Icon, fields); err != nil {
					fail("fieldcollections", err)
					continue
				}
				counts["fieldcollections_created"]++
				continue
			}
			if _, err := state.FieldCollections.Update(r.Context(), access, entry.Key, entry.Title, entry.GroupName, entry.Icon, fields); err != nil {
				fail("fieldcollections", err)
				continue
			}
			counts["fieldcollections_updated"]++
		}

		for _, entry := range request.SelectOptions {
			options, err := json.Marshal(entry.Options)
			if err != nil {
				fail("selectoptions", err)
				continue
			}
			var filter json.RawMessage
			if entry.SourceFilter != nil {
				filter, err = json.Marshal(entry.SourceFilter)
				if err != nil {
					fail("selectoptions", err)
					continue
				}
			}
			existing, err := state.SelectOptions.Get(r.Context(), access, entry.Key)
			if err != nil {
				fail("selectoptions", err)
				continue
			}
			if existing == nil {
				if _, err := state.SelectOptions.Create(r.Context(), access, entry.Key, entry.Title, entry.GroupName, entry.AdminOnly, options, entry.SourceClassKey, entry.SourceField, filter); err != nil {
					fail("selectoptions", err)
					continue
				}
				counts["selectoptions_created"]++
				continue
			}
			if _, err := state.SelectOptions.Update(r.Context(), access, entry.Key, entry.Title, entry.GroupName, entry.AdminOnly, options, entry.SourceClassKey, entry.SourceField, filter); err != nil {
				fail("selectoptions", err)
				continue
			}
			counts["selectoptions_updated"]++
		}

		if len(request.QuantityValues) > 0 && state.QuantityValues != nil {
			// Quantity values import through the CSV upsert path (same
			// validation as the CSV import).
			csvLines := []string{"id;abbreviation;name;base_unit;factor;offset;converter"}
			for _, entry := range request.QuantityValues {
				csvLines = append(csvLines, strings.Join([]string{
					entry.ID, entry.Abbreviation, entry.Name, entry.BaseUnit,
					formatFloat(entry.Factor), formatFloat(entry.Offset), entry.Converter,
				}, ";"))
			}
			imported, err := state.QuantityValues.ImportCSV(r.Context(), access, strings.Join(csvLines, "\n"))
			if err != nil {
				fail("quantityvalues", err)
			} else {
				counts["quantityvalues_imported"] += imported
			}
		}

		if firstError != nil {
			writeJSON(w, http.StatusMultiStatus, map[string]any{"imported": counts, "error": firstError.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"imported": counts})
	}
}

type classBundleEntry struct {
	Key        string          `json:"key"`
	Name       string          `json:"name"`
	GroupName  string          `json:"group_name"`
	Icon       *string         `json:"icon"`
	Definition any             `json:"definition"`
}

type collectionBundleEntry struct {
	Key       string          `json:"key"`
	Title     string          `json:"title"`
	GroupName string          `json:"group_name"`
	Icon      string          `json:"icon"`
	Fields    any             `json:"fields"`
}

type optionBundleEntry struct {
	Key            string `json:"key"`
	Title          string `json:"title"`
	GroupName      string `json:"group_name"`
	AdminOnly      bool   `json:"admin_only"`
	Options        any    `json:"options"`
	SourceClassKey string `json:"source_class_key"`
	SourceField    string `json:"source_field"`
	SourceFilter   any    `json:"source_filter"`
}

type quantityBundleEntry struct {
	ID           string  `json:"id"`
	Abbreviation string  `json:"abbreviation"`
	Name         string  `json:"name"`
	BaseUnit     string  `json:"base_unit"`
	Factor       float64 `json:"factor"`
	Offset       float64 `json:"offset"`
	Converter    string  `json:"converter"`
}

// formatFloat renders a float for the CSV import (g keeps it short).
func formatFloat(value float64) string {
	return strconv.FormatFloat(value, 'g', -1, 64)
}

// registerSchemaIORoutes adds the bundle endpoints.
func registerSchemaIORoutes(api chi.Router, state *service.AppState) {
	api.Post("/schema/export", apiExportSchemaBundle(state))
	api.Post("/schema/import", apiWithCSRF(state, apiImportSchemaBundle(state)))
}
