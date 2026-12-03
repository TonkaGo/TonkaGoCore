package admin

// Rename and lock endpoints for the object and asset trees.

import (
	"net/http"

	"github.com/patina-cms/patina/internal/service"
)

func apiRenameObject(state *service.AppState) http.HandlerFunc {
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
			Key string `json:"key"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		object, err := state.Objects.Rename(r.Context(), access, id, request.Key)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":   object.ID,
			"key":  object.Key,
			"path": object.Path,
		})
	}
}

func apiLockObject(state *service.AppState) http.HandlerFunc {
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
			Locked bool `json:"locked"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		object, err := state.Objects.SetLocked(r.Context(), access, id, request.Locked)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":     object.ID,
			"locked": object.Locked,
		})
	}
}

func apiMoveObject(state *service.AppState) http.HandlerFunc {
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
			ParentID *int64 `json:"parent_id"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		object, err := state.Objects.Move(r.Context(), access, id, request.ParentID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":   object.ID,
			"path": object.Path,
		})
	}
}

func apiRenameAsset(state *service.AppState) http.HandlerFunc {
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
			Filename string `json:"filename"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		asset, err := state.Assets.Rename(r.Context(), access, id, request.Filename)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":       asset.ID,
			"filename": asset.Filename,
			"path":     asset.Path,
		})
	}
}

func apiLockAsset(state *service.AppState) http.HandlerFunc {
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
			Locked bool `json:"locked"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		asset, err := state.Assets.SetLocked(r.Context(), access, id, request.Locked)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":     asset.ID,
			"locked": asset.Locked,
		})
	}
}

func apiMoveAsset(state *service.AppState) http.HandlerFunc {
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
			ParentID *int64 `json:"parent_id"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		asset, err := state.Assets.Move(r.Context(), access, id, request.ParentID)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id":   asset.ID,
			"path": asset.Path,
		})
	}
}
