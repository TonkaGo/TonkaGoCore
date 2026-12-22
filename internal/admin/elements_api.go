package admin

// Element extras endpoints (editor style, one shared set for
// documents, assets and objects): /admin/api/v1/elements/{kind}/{id}/
// properties|tags|notes plus the tag tree and the predefined property
// definitions (Verwaltung).

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// resolveElementKind reads and validates the {kind} URL param.
func resolveElementKind(w http.ResponseWriter, r *http.Request) (string, bool) {
	kind := chi.URLParam(r, "kind")
	if !core.ValidElementKind(kind) {
		writeAPIError(w, r, http.StatusBadRequest, "bad_request", "kind must be document, asset or object.", nil)
		return "", false
	}
	return kind, true
}

// resolveElementIDNamed reads and validates a numeric URL param.
func resolveElementIDNamed(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id < 1 {
		writeAPIError(w, r, http.StatusBadRequest, "bad_request", fmt.Sprintf("%s must be a positive number.", name), nil)
		return 0, false
	}
	return id, true
}

// resolveElementPath loads the element path (admin read; the element
// must exist). Returns ok=false after writing the response.
func resolveElementPath(state *service.AppState, w http.ResponseWriter, r *http.Request, kind string, id int64) (string, bool) {
	adminAccess := core.UserAccess{IsAdmin: true}
	var path string
	var found bool
	switch kind {
	case core.ElementKindDocument:
		document, err := state.Documents.Get(r.Context(), adminAccess, id)
		if err == nil && document != nil {
			path, found = document.Path, true
		}
	case core.ElementKindAsset:
		asset, err := state.Assets.Get(r.Context(), adminAccess, id)
		if err == nil && asset != nil {
			path, found = asset.Path, true
		}
	case core.ElementKindObject:
		object, err := state.Objects.Get(r.Context(), adminAccess, id)
		if err == nil && object != nil {
			path, found = object.Path, true
		}
	}
	if !found {
		writeAPIError(w, r, http.StatusNotFound, "not_found", "Element not found.", nil)
		return "", false
	}
	return path, true
}

// apiElementExtras returns the resolved extras snapshot of an element
// (properties with inheritance, tags, notes).
func apiElementExtras(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		kind, ok := resolveElementKind(w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		path, ok := resolveElementPath(state, w, r, kind, id)
		if !ok {
			return
		}
		properties, err := state.ElementExtras.ListProperties(r.Context(), access, kind, id, path)
		if err != nil {
			respondError(w, r, err)
			return
		}
		tags, err := state.ElementExtras.ListElementTags(r.Context(), access, kind, id, path)
		if err != nil {
			respondError(w, r, err)
			return
		}
		notes, err := state.ElementExtras.ListElementNotes(r.Context(), access, kind, id, path)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, core.ElementExtrasSnapshot{Properties: properties, Tags: tags, Notes: notes})
	}
}

// apiSetElementProperty stores one property (POST body: property).
func apiSetElementProperty(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		kind, ok := resolveElementKind(w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		path, ok := resolveElementPath(state, w, r, kind, id)
		if !ok {
			return
		}
		var property core.ElementProperty
		if err := decodeJSON(r, &property); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid request.", nil)
			return
		}
		if err := state.ElementExtras.SetProperty(r.Context(), access, kind, id, path, property); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// apiDeleteElementProperty removes one own property.
func apiDeleteElementProperty(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		kind, ok := resolveElementKind(w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		path, ok := resolveElementPath(state, w, r, kind, id)
		if !ok {
			return
		}
		key := chi.URLParam(r, "key")
		if key == "" {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "key is missing.", nil)
			return
		}
		if err := state.ElementExtras.DeleteProperty(r.Context(), access, kind, id, path, key); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// apiListPredefinedForElement returns the definitions offered for one
// element (editor-style property picker; view right on the element).
func apiListPredefinedForElement(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		kind, ok := resolveElementKind(w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		path, ok := resolveElementPath(state, w, r, kind, id)
		if !ok {
			return
		}
		definitions, err := state.ElementExtras.ListPredefinedForElement(r.Context(), access, kind, path)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, definitions)
	}
}

// apiListPredefinedProperties returns all predefined definitions.
func apiListPredefinedProperties(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		definitions, err := state.ElementExtras.ListPredefined(r.Context(), access)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, definitions)
	}
}

// apiSavePredefinedProperty creates (no id) or updates (id set) a
// predefined definition.
func apiSavePredefinedProperty(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var definition core.NewPredefinedProperty
		if err := decodeJSON(r, &definition); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid request.", nil)
			return
		}
		idParam := chi.URLParam(r, "id")
		if idParam == "" {
			created, err := state.ElementExtras.CreatePredefined(r.Context(), access, definition)
			if err != nil {
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusCreated, created)
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		updated, err := state.ElementExtras.UpdatePredefined(r.Context(), access, id, definition)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	}
}

// apiDeletePredefinedProperty removes a definition.
func apiDeletePredefinedProperty(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		if err := state.ElementExtras.DeletePredefined(r.Context(), access, id); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// apiListTags returns the flat tag list.
func apiListTags(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		tags, err := state.ElementExtras.ListTags(r.Context(), access)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, tags)
	}
}

// apiSaveTag creates (no id) or updates (id set) a tag.
func apiSaveTag(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var tag core.NewTag
		if err := decodeJSON(r, &tag); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid request.", nil)
			return
		}
		idParam := chi.URLParam(r, "id")
		if idParam == "" {
			created, err := state.ElementExtras.CreateTag(r.Context(), access, tag)
			if err != nil {
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusCreated, created)
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		updated, err := state.ElementExtras.UpdateTag(r.Context(), access, id, tag)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	}
}

// apiDeleteTag removes a tag.
func apiDeleteTag(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		if err := state.ElementExtras.DeleteTag(r.Context(), access, id); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// apiAssignElementTag assigns (POST) or removes (DELETE) one tag.
func apiAssignElementTag(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		kind, ok := resolveElementKind(w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		path, ok := resolveElementPath(state, w, r, kind, id)
		if !ok {
			return
		}
		tagID, ok := resolveElementIDNamed(w, r, "tagId")
		if !ok {
			return
		}
		var err error
		if r.Method == http.MethodPost {
			err = state.ElementExtras.AssignTag(r.Context(), access, kind, id, path, tagID)
		} else {
			err = state.ElementExtras.UnassignTag(r.Context(), access, kind, id, path, tagID)
		}
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// apiAssignTagsToChildren assigns the given tags to every
// descendant of the element (Editor "Tags auf Kinder anwenden").
func apiAssignTagsToChildren(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		kind, ok := resolveElementKind(w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		path, ok := resolveElementPath(state, w, r, kind, id)
		if !ok {
			return
		}
		var request struct {
			TagIDs []int64 `json:"tag_ids"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		count, err := state.ElementExtras.AssignTagsToChildren(r.Context(), access, kind, id, path, request.TagIDs)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"count": count})
	}
}

// apiElementNotes lists the notes of an element.
func apiElementNotes(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		kind, ok := resolveElementKind(w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		path, ok := resolveElementPath(state, w, r, kind, id)
		if !ok {
			return
		}
		notes, err := state.ElementExtras.ListElementNotes(r.Context(), access, kind, id, path)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, notes)
	}
}

// apiNotesOverview lists the newest notes of all elements the user
// may view (communication → notes). Filtering and paging happen in
// the studio.
func apiNotesOverview(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		adminAccess := core.UserAccess{IsAdmin: true}
		resolve := func(kind string, id int64) (string, bool) {
			switch kind {
			case core.ElementKindDocument:
				if document, err := state.Documents.Get(r.Context(), adminAccess, id); err == nil && document != nil {
					return document.Path, true
				}
			case core.ElementKindAsset:
				if asset, err := state.Assets.Get(r.Context(), adminAccess, id); err == nil && asset != nil {
					return asset.Path, true
				}
			case core.ElementKindObject:
				if object, err := state.Objects.Get(r.Context(), adminAccess, id); err == nil && object != nil {
					return object.Path, true
				}
			}
			return "", false
		}
		entries, err := state.ElementExtras.ListNotesOverview(r.Context(), access, resolve)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, entries)
	}
}

// apiAddElementNote stores a note authored by the session user.
func apiAddElementNote(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		kind, ok := resolveElementKind(w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		path, ok := resolveElementPath(state, w, r, kind, id)
		if !ok {
			return
		}
		var note core.NewElementNote
		if err := decodeJSON(r, &note); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid request.", nil)
			return
		}
		created, err := state.ElementExtras.AddNote(r.Context(), access, userID, kind, id, path, note)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
	}
}

// apiDeleteElementNote removes one note (rights of the element apply).
func apiDeleteElementNote(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		kind, ok := resolveElementKind(w, r)
		if !ok {
			return
		}
		id, ok := resolveElementIDNamed(w, r, "id")
		if !ok {
			return
		}
		path, ok := resolveElementPath(state, w, r, kind, id)
		if !ok {
			return
		}
		noteID, ok := resolveElementIDNamed(w, r, "noteId")
		if !ok {
			return
		}
		if err := state.ElementExtras.DeleteNote(r.Context(), access, kind, id, path, noteID); err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// registerElementExtrasRoutes adds the element extras endpoints to the
// API router (one shared set for documents, assets and objects).
func registerElementExtrasRoutes(api chi.Router, state *service.AppState) {
	api.Get("/tags", apiListTags(state))
	api.Post("/tags", apiWithCSRF(state, apiSaveTag(state)))
	api.Put("/tags/{id}", apiWithCSRF(state, apiSaveTag(state)))
	api.Delete("/tags/{id}", apiWithCSRF(state, apiDeleteTag(state)))
	api.Get("/predefined-properties", apiListPredefinedProperties(state))
	api.Post("/predefined-properties", apiWithCSRF(state, apiSavePredefinedProperty(state)))
	api.Put("/predefined-properties/{id}", apiWithCSRF(state, apiSavePredefinedProperty(state)))
	api.Delete("/predefined-properties/{id}", apiWithCSRF(state, apiDeletePredefinedProperty(state)))
	api.Get("/elements/{kind}/{id}/extras", apiElementExtras(state))
	api.Get("/elements/{kind}/{id}/predefined", apiListPredefinedForElement(state))
	api.Post("/elements/{kind}/{id}/properties", apiWithCSRF(state, apiSetElementProperty(state)))
	api.Delete("/elements/{kind}/{id}/properties/{key}", apiWithCSRF(state, apiDeleteElementProperty(state)))
	api.Post("/elements/{kind}/{id}/tags/{tagId}", apiWithCSRF(state, apiAssignElementTag(state)))
	api.Post("/elements/{kind}/{id}/tags-children", apiWithCSRF(state, apiAssignTagsToChildren(state)))
	api.Delete("/elements/{kind}/{id}/tags/{tagId}", apiWithCSRF(state, apiAssignElementTag(state)))
	api.Get("/notes", apiNotesOverview(state))
	api.Get("/elements/{kind}/{id}/notes", apiElementNotes(state))
	api.Post("/elements/{kind}/{id}/notes", apiWithCSRF(state, apiAddElementNote(state)))
	api.Delete("/elements/{kind}/{id}/notes/{noteId}", apiWithCSRF(state, apiDeleteElementNote(state)))
}
