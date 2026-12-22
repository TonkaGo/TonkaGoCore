package admin

import (
	"net/http"

	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// --- search and field types ---

func apiSearch(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		term := r.URL.Query().Get("q")
		result, err := state.Objects.Search(r.Context(), access, term)
		if err != nil {
			respondError(w, r, err)
			return
		}
		classRows := make([]map[string]any, 0, len(result.Classes))
		for _, class := range result.Classes {
			definition, err := service.ParsedDefinition(class)
			if err != nil {
				respondError(w, r, err)
				return
			}
			classRows = append(classRows, map[string]any{
				"id":         class.ID,
				"name":       class.Name,
				"definition": definition,
			})
		}
		objectRows := make([]map[string]any, 0, len(result.Objects))
		for _, object := range result.Objects {
			className := any(nil)
			if object.ClassID != nil {
				class, err := state.Classes.Get(r.Context(), *object.ClassID)
				if err != nil {
					respondError(w, r, err)
					return
				}
				if class != nil {
					className = class.Name
				}
			}
			objectRows = append(objectRows, map[string]any{
				"id":         object.ID,
				"path":       object.Path,
				"type":       object.Type,
				"class_name": className,
				"published":  object.Published,
				"updated_at": object.UpdatedAt,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"classes": classRows,
			"objects": objectRows,
		})
	}
}

func apiFieldTypes(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		types := make([]map[string]any, 0)
		for _, fieldType := range fields.FieldTypes() {
			definition, ok := fields.LookupFieldType(fieldType)
			if !ok {
				continue
			}
			types = append(types, map[string]any{
				"name":             string(fieldType),
				"label":            localize(r, definition.Label),
				"group":            localize(r, definition.Group),
				"editor_kind":      definition.EditorKind,
				"requires_options": definition.RequiresOptions,
			})
		}
		writeJSON(w, http.StatusOK, types)
	}
}
