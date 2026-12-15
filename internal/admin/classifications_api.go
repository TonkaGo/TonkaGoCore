package admin

// Classification store API: groups and typed keys administration
// plus assignment of a group to an object class (the keys become
// real class fields). All operations require classes.manage
// (enforced by the service).

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/tonkago/tonkago/internal/service"
)

type classificationGroupRequest struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type classificationKeyRequest struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Options     []string `json:"options"`
	Unit        string   `json:"unit"`
	Description string   `json:"description"`
}

type classificationAssignRequest struct {
	ClassID int64 `json:"class_id"`
}

func classificationAvailable(w http.ResponseWriter, state *service.AppState) bool {
	if state.Classifications == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "unavailable", "Nicht verfügbar.", nil)
		return false
	}
	return true
}

func apiListClassifications(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok || !classificationAvailable(w, state) {
			return
		}
		groups, err := state.Classifications.List(r.Context(), access)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"groups": groups})
	}
}

func apiCreateClassificationGroup(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok || !classificationAvailable(w, state) {
			return
		}
		var request classificationGroupRequest
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		group, err := state.Classifications.CreateGroup(r.Context(), access, request.Key, request.Name, request.Description)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, group)
	}
}

func apiUpdateClassificationGroup(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok || !classificationAvailable(w, state) {
			return
		}
		id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige id.", nil)
			return
		}
		var request classificationGroupRequest
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		group, err := state.Classifications.UpdateGroup(r.Context(), access, id, request.Name, request.Description)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, group)
	}
}

func apiDeleteClassificationGroup(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok || !classificationAvailable(w, state) {
			return
		}
		id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige id.", nil)
			return
		}
		if err := state.Classifications.DeleteGroup(r.Context(), access, id); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func apiCreateClassificationKey(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok || !classificationAvailable(w, state) {
			return
		}
		groupID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige id.", nil)
			return
		}
		var request classificationKeyRequest
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		key, err := state.Classifications.CreateKey(r.Context(), access, groupID, request.Key, request.Name, request.Type, request.Options, request.Unit, request.Description)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, key)
	}
}

func apiUpdateClassificationKey(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok || !classificationAvailable(w, state) {
			return
		}
		id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige id.", nil)
			return
		}
		var request classificationKeyRequest
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		key, err := state.Classifications.UpdateKey(r.Context(), access, id, request.Name, request.Type, request.Options, request.Unit, request.Description)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, key)
	}
}

func apiDeleteClassificationKey(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok || !classificationAvailable(w, state) {
			return
		}
		id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige id.", nil)
			return
		}
		if err := state.Classifications.DeleteKey(r.Context(), access, id); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func apiAssignClassification(state *service.AppState) http.HandlerFunc {
	return classificationAssignHandler(state, true)
}

func apiUnassignClassification(state *service.AppState) http.HandlerFunc {
	return classificationAssignHandler(state, false)
}

func classificationAssignHandler(state *service.AppState, assign bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok || !classificationAvailable(w, state) {
			return
		}
		groupID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige id.", nil)
			return
		}
		var request classificationAssignRequest
		if err := decodeJSON(r, &request); err != nil || request.ClassID < 1 {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige class_id.", nil)
			return
		}
		var class any
		var assignErr error
		if assign {
			class, assignErr = state.Classifications.AssignToClass(r.Context(), access, groupID, request.ClassID)
		} else {
			class, assignErr = state.Classifications.UnassignFromClass(r.Context(), access, groupID, request.ClassID)
		}
		if assignErr != nil {
			respondError(w, r, assignErr)
			return
		}
		writeJSON(w, http.StatusOK, class)
	}
}
