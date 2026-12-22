package admin

import (
	"encoding/json"
	"net/http"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// --- classes ---

func classResponse(w http.ResponseWriter, r *http.Request, state *service.AppState, class core.ObjectClass, status int) {
	definition, err := service.ParsedDefinition(class)
	if err != nil {
		respondError(w, r, err)
		return
	}
	writeJSON(w, status, map[string]any{
		"id":         class.ID,
		"key":        class.Key,
		"name":       class.Name,
		"group_name": class.GroupName,
		"icon":       class.Icon,
		"definition": definition,
		"created_at": class.CreatedAt,
		"updated_at": class.UpdatedAt,
	})
}

func apiListClasses(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		classes, err := state.Classes.List(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(classes))
		for _, class := range classes {
			if !accessAllowsClass(access, class) {
				continue
			}
			definition, err := service.ParsedDefinition(class)
			if err != nil {
				respondError(w, r, err)
				return
			}
			rows = append(rows, map[string]any{
				"id":         class.ID,
				"key":        class.Key,
				"name":       class.Name,
				"group_name": class.GroupName,
				"icon":       class.Icon,
				"definition": definition,
				"created_at": class.CreatedAt,
				"updated_at": class.UpdatedAt,
			})
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func apiCreateClass(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Name       string          `json:"name"`
			Key        string          `json:"key"`
			GroupName  string          `json:"group_name"`
			Definition json.RawMessage `json:"definition"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		class, err := state.Classes.Create(r.Context(), access, request.Key, request.Name, request.Definition)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if request.GroupName != "" {
			class, err = state.Classes.UpdateIdentity(r.Context(), access, class.ID, class.Name, request.GroupName)
			if err != nil {
				respondError(w, r, err)
				return
			}
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"id":         class.ID,
			"key":        class.Key,
			"name":       class.Name,
			"created_at": class.CreatedAt,
		})
	}
}

func apiGetClass(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		class, err := state.Classes.Get(r.Context(), id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if class == nil || !accessAllowsClass(access, *class) {
			writeAPIError(w, http.StatusNotFound, "not_found", "Nicht gefunden.", nil)
			return
		}
		classResponse(w, r, state, *class, http.StatusOK)
	}
}

func apiUpdateClass(state *service.AppState) http.HandlerFunc {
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
			Definition      json.RawMessage `json:"definition"`
			ConfirmDataLoss bool            `json:"confirm_data_loss"`
			Name            *string         `json:"name"`
			GroupName       *string         `json:"group_name"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		class, err := state.Classes.Update(r.Context(), access, id, request.Definition, request.ConfirmDataLoss)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if request.Name != nil || request.GroupName != nil {
			name := class.Name
			groupName := class.GroupName
			if request.Name != nil {
				name = *request.Name
			}
			if request.GroupName != nil {
				groupName = *request.GroupName
			}
			class, err = state.Classes.UpdateIdentity(r.Context(), access, id, name, groupName)
			if err != nil {
				respondError(w, r, err)
				return
			}
		}
		classResponse(w, r, state, class, http.StatusOK)
	}
}

func apiDeleteClass(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		if err := state.Classes.Delete(r.Context(), access, id); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
