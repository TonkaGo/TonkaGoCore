package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// --- objects ---

// objectMap serializes an object with snake_case API fields.
func objectMap(state *service.AppState, r *http.Request, object core.Object) (map[string]any, error) {
	className := any(nil)
	var passwordFields map[string]bool
	if object.ClassID != nil {
		class, err := state.Classes.Get(r.Context(), *object.ClassID)
		if err != nil {
			return nil, err
		}
		if class != nil {
			className = class.Name
			if definition, err := service.ParsedDefinition(*class); err == nil {
				for _, field := range definition.Fields {
					if field.FieldType == fields.FieldPassword {
						if passwordFields == nil {
							passwordFields = map[string]bool{}
						}
						passwordFields[field.Name] = true
					}
				}
			}
		}
	}
	var data json.RawMessage
	if len(object.Data) > 0 {
		data = object.Data
	} else {
		data = json.RawMessage("{}")
	}
	if len(passwordFields) > 0 {
		// Password-typed fields are write-only: never expose the
		// stored hash (or a legacy plaintext value) on reads.
		decoder := json.NewDecoder(strings.NewReader(string(data)))
		decoder.UseNumber()
		var decoded map[string]any
		if err := decoder.Decode(&decoded); err == nil {
			for name := range passwordFields {
				delete(decoded, name)
			}
			if marshaled, err := json.Marshal(decoded); err == nil {
				data = marshaled
			}
		}
	}
	return map[string]any{
		"id":             object.ID,
		"parent_id":      object.ParentID,
		"key":            object.Key,
		"path":           object.Path,
		"type":           object.Type,
		"class_id":       object.ClassID,
		"class_name":     className,
		"inherit_parent": object.InheritParent,
		"published":      object.Published,
		"data":           data,
		"sort_index":     object.SortIndex,
		"updated_at":     object.UpdatedAt,
	}, nil
}

func objectResponse(state *service.AppState, w http.ResponseWriter, r *http.Request, object core.Object, status int) {
	mapped, err := objectMap(state, r, object)
	if err != nil {
		respondError(w, r, err)
		return
	}
	writeJSON(w, status, mapped)
}

// apiID parses the {id} path parameter; garbage answers 404.
func apiID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := apiIDValue(r)
	if !ok {
		writeAPIError(w, r, http.StatusNotFound, "not_found", "Not found.", nil)
		return 0, false
	}
	return id, true
}

// apiIDValue parses the {id} path parameter without writing a response.
func apiIDValue(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id < 1 {
		return 0, false
	}
	return id, true
}

func apiListObjects(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var nodes []core.Object
		if raw := r.URL.Query().Get("parent_id"); raw != "" {
			parentID, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || parentID < 1 {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid parent_id.", nil)
				return
			}
			nodes, err = state.Objects.ListChildren(r.Context(), access, parentID)
			if err != nil {
				respondError(w, r, err)
				return
			}
		} else {
			var err error
			nodes, err = state.Objects.ListRoots(r.Context(), access)
			if err != nil {
				respondError(w, r, err)
				return
			}
		}
		rows := make([]map[string]any, 0, len(nodes))
		for _, node := range nodes {
			rows = append(rows, map[string]any{
				"id":             node.ID,
				"parent_id":      node.ParentID,
				"key":            node.Key,
				"path":           node.Path,
				"type":           node.Type,
				"class_id":       node.ClassID,
				"class_name":     node.TreeClassName,
				"class_key":      node.TreeClassKey,
				"inherit_parent": node.InheritParent,
				"child_count":    node.ChildCount,
				"published":      node.Published,
				"updated_at":     node.UpdatedAt,
			})
		}
		_ = userID
		writeJSON(w, http.StatusOK, rows)
	}
}

func apiCreateObject(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Kind          string         `json:"kind"`
			Key           string         `json:"key"`
			ParentID      *int64         `json:"parent_id"`
			Class         string         `json:"class"`
			Data          map[string]any `json:"data"`
			SortIndex     int            `json:"sort_index"`
			InheritParent bool           `json:"inherit_parent"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		var object core.Object
		var err error
		if request.InheritParent {
			if request.Kind == core.ObjectTypeFolder || request.ParentID == nil || request.Class != "" {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", "An inheriting object needs a parent object and takes over its class.", nil)
				return
			}
			object, err = state.Objects.CreateInheritedObject(r.Context(), access, userID, *request.ParentID, request.Key, request.Data, request.SortIndex)
		} else if request.Kind == core.ObjectTypeFolder {
			object, err = state.Objects.CreateFolder(r.Context(), access, userID, request.ParentID, request.Key, request.SortIndex)
		} else {
			object, err = state.Objects.CreateObject(r.Context(), access, userID, request.ParentID, request.Key, request.Class, request.Data, request.SortIndex)
		}
		if err != nil {
			respondError(w, r, err)
			return
		}
		objectResponse(state, w, r, object, http.StatusCreated)
	}
}

func apiGetObject(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		object, err := state.Objects.Get(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if object == nil {
			writeAPIError(w, r, http.StatusNotFound, "not_found", "Not found.", nil)
			return
		}

		var inherited *service.InheritedWorkingState
		if object.InheritParent {
			working, err := state.Objects.InheritedWorkingState(r.Context(), access, id)
			if err != nil {
				respondError(w, r, err)
				return
			}
			if !working.Object.InheritParent {
				respondError(w, r, core.ErrConflict)
				return
			}
			inherited = &working
			object = &working.Object
		}
		objectDTO, err := objectMap(state, r, *object)
		if err != nil {
			respondError(w, r, err)
			return
		}
		detail := map[string]any{"object": objectDTO}
		if object.Type == core.ObjectTypeObject && object.ClassID != nil {
			completeness, err := state.Objects.Completeness(r.Context(), object, inherited)
			if err != nil {
				respondError(w, r, err)
				return
			}
			detail["completeness"] = completeness
		}
		if inherited != nil {
			for _, field := range inherited.Definition.Fields {
				if field.FieldType == fields.FieldPassword {
					delete(inherited.Overrides, field.Name)
					delete(inherited.EffectiveData, field.Name)
					delete(inherited.ParentData, field.Name)
				}
			}
			detail["inheritance"] = map[string]any{
				"overrides":      inherited.Overrides,
				"effective_data": inherited.EffectiveData,
				"parent_data":    inherited.ParentData,
				"origins":        inherited.Origins,
				"base_version":   inherited.BaseVersion,
			}
		}
		if object.Type == core.ObjectTypeObject && object.ClassID != nil {
			class, err := state.Classes.Get(r.Context(), *object.ClassID)
			if err != nil {
				respondError(w, r, err)
				return
			}
			if class != nil {
				detail["class_name"] = class.Name
				if inherited != nil {
					detail["class_definition"] = inherited.Definition
				} else {
					definition, err := service.ParsedDefinition(*class)
					if err != nil {
						respondError(w, r, err)
						return
					}
					detail["class_definition"] = definition
				}
			}
		}
		history, err := state.Objects.History(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		// object.data is the published state. An editor continues with the
		// newest saved version, otherwise it would drop the draft.
		if inherited == nil && object.Type == core.ObjectTypeObject && len(history) > 0 {
			working, err := state.Objects.VersionData(r.Context(), access, id, history[0].Number)
			if err != nil {
				respondError(w, r, err)
				return
			}
			detail["working_data"] = working
		}
		versions := make([]map[string]any, 0, len(history))
		for _, version := range history {
			versions = append(versions, map[string]any{
				"number":         version.Number,
				"kind":           version.Kind,
				"note":           version.Note,
				"restored_from":  version.RestoredFrom,
				"schema_version": version.SchemaVersion,
				"pinned":         version.Pinned,
				"created_at":     version.CreatedAt,
				"user_id":        version.UserID,
				"actor_kind":     version.ActorKind,
			})
		}
		detail["versions"] = versions
		writeJSON(w, http.StatusOK, detail)
	}
}

// apiObjectVersionData returns one version's snapshot data for the
// version-history field preview (view right enforced by the service).
func apiObjectVersionData(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		number, ok := apiVersionNumber(w, r)
		if !ok {
			return
		}
		data, err := state.Objects.VersionData(r.Context(), access, id, number)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"number": number, "data": data})
	}
}

func apiSaveObject(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Data        map[string]any  `json:"data"`
			BaseVersion int             `json:"base_version"`
			Note        *string         `json:"note"`
			Overrides   *map[string]any `json:"overrides"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		var result core.ObjectVersionResult
		var err error
		if request.Overrides != nil {
			if request.Data != nil || request.BaseVersion <= 0 {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Overrides require a base version and must not be combined with data.", nil)
				return
			}
			result, err = state.Objects.SaveInheritedObject(r.Context(), access, userID, id, *request.Overrides, request.BaseVersion, request.Note)
		} else {
			result, err = state.Objects.Save(r.Context(), access, userID, id, request.Data, request.BaseVersion, request.Note)
		}
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"version":           result.Version,
			"skipped_duplicate": result.SkippedDuplicate,
		})
	}
}

func apiPublishObject(state *service.AppState) http.HandlerFunc {
	return apiStatusAction(state, func(s *service.AppState, ctx requestContext) (core.ObjectVersionResult, error) {
		return s.Objects.Publish(ctx.Ctx, ctx.Access, ctx.UserID, ctx.ID, ctx.BaseVersion)
	})
}

func apiUnpublishObject(state *service.AppState) http.HandlerFunc {
	return apiStatusAction(state, func(s *service.AppState, ctx requestContext) (core.ObjectVersionResult, error) {
		return s.Objects.Unpublish(ctx.Ctx, ctx.Access, ctx.UserID, ctx.ID, ctx.BaseVersion)
	})
}

type requestContext struct {
	Ctx         context.Context
	Access      core.UserAccess
	UserID      int64
	ID          int64
	BaseVersion int
}

func apiStatusAction(state *service.AppState, action func(*service.AppState, requestContext) (core.ObjectVersionResult, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			BaseVersion int `json:"base_version"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		result, err := action(state, requestContext{
			Ctx: r.Context(), Access: access, UserID: userID, ID: id, BaseVersion: request.BaseVersion,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"version":           result.Version,
			"skipped_duplicate": result.SkippedDuplicate,
		})
	}
}

func apiRestoreObject(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Number int `json:"number"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		result, err := state.Objects.Restore(r.Context(), access, userID, id, request.Number)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"version":           result.Version,
			"skipped_duplicate": result.SkippedDuplicate,
		})
	}
}

func apiDeleteObject(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		object, err := state.Objects.Get(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if object == nil {
			respondError(w, r, core.ErrNotFound)
			return
		}
		deleteWithDependencies(state, w, r, core.ElementKindObject, id, object.Path, access, func() error {
			return state.Objects.DeleteForced(r.Context(), access, id)
		})
	}
}
