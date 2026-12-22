package admin

// Bulk edits of the object and asset grids: one action for up to
// service.MaxBulkElements elements, with one result per element.

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

type bulkRequest struct {
	IDs      []int64 `json:"ids"`
	Action   string  `json:"action"`
	Field    string  `json:"field"`
	Language string  `json:"language"`
	Value    any     `json:"value"`
	TagID    int64   `json:"tag_id"`
}

type bulkFailure struct {
	ID      int64  `json:"id"`
	Message string `json:"message"`
}

type bulkEdit func(ctx context.Context, access core.UserAccess, userID, id int64) error

// apiBulk decodes the request, lets the caller pick the action and runs it
// for each element.
func apiBulk(state *service.AppState, choose func(bulkRequest) bulkEdit) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request bulkRequest
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		slices.Sort(request.IDs)
		ids := slices.Compact(request.IDs)
		if len(ids) == 0 || len(ids) > service.MaxBulkElements || ids[0] < 1 {
			respondError(w, r, fmt.Errorf("%w: Choose between 1 and %d entries", core.ErrInvalid, service.MaxBulkElements))
			return
		}
		edit := choose(request)
		if edit == nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Unknown action.", nil)
			return
		}
		done := 0
		failures := []bulkFailure{}
		for _, id := range ids {
			// The client is gone: leave the remaining elements alone.
			if r.Context().Err() != nil {
				return
			}
			if err := edit(r.Context(), access, userID, id); err != nil {
				failures = append(failures, bulkFailure{ID: id, Message: bulkMessage(r, id, err)})
				continue
			}
			done++
		}
		writeJSON(w, http.StatusOK, map[string]any{"done": done, "failures": failures})
	}
}

// bulkMessage words one failure like the single edit would; unexpected
// errors go to the log and stay generic for the client.
func bulkMessage(r *http.Request, id int64, err error) string {
	status, _, message, _ := mapServiceError(err)
	if status == http.StatusInternalServerError {
		slog.ErrorContext(r.Context(), "bulk edit failed", "id", id, "error", err)
	}
	return localize(r, message)
}

// bulkTagEdit adds or removes one tag; nil for other actions.
func bulkTagEdit(state *service.AppState, kind string, request bulkRequest) bulkEdit {
	if (request.Action != "add_tag" && request.Action != "remove_tag") || request.TagID < 1 {
		return nil
	}
	return func(ctx context.Context, access core.UserAccess, _, id int64) error {
		var path string
		// Read with the caller's own rights: an invisible element answers
		// like in any other request.
		if kind == core.ElementKindAsset {
			asset, err := state.Assets.Get(ctx, access, id)
			if err != nil {
				return err
			}
			if asset == nil {
				return core.ErrNotFound
			}
			path = asset.Path
		} else {
			object, err := state.Objects.Get(ctx, access, id)
			if err != nil {
				return err
			}
			if object == nil {
				return core.ErrNotFound
			}
			path = object.Path
		}
		if request.Action == "add_tag" {
			return state.ElementExtras.AssignTag(ctx, access, kind, id, path, request.TagID)
		}
		return state.ElementExtras.UnassignTag(ctx, access, kind, id, path, request.TagID)
	}
}

func apiBulkObjects(state *service.AppState) http.HandlerFunc {
	return apiBulk(state, func(request bulkRequest) bulkEdit {
		switch request.Action {
		case "set":
			return func(ctx context.Context, access core.UserAccess, userID, id int64) error {
				return state.Objects.SetField(ctx, access, userID, id, request.Field, request.Language, request.Value)
			}
		case "publish", "unpublish":
			return func(ctx context.Context, access core.UserAccess, userID, id int64) error {
				return state.Objects.SetPublished(ctx, access, userID, id, request.Action == "publish")
			}
		}
		return bulkTagEdit(state, core.ElementKindObject, request)
	})
}

func apiBulkAssets(state *service.AppState) http.HandlerFunc {
	return apiBulk(state, func(request bulkRequest) bulkEdit {
		if request.Action != "set" {
			return bulkTagEdit(state, core.ElementKindAsset, request)
		}
		text, ok := request.Value.(string)
		if !ok {
			return nil
		}
		return func(ctx context.Context, access core.UserAccess, userID, id int64) error {
			return state.Assets.SetMetadataText(ctx, access, userID, id, request.Field, request.Language, text)
		}
	})
}

func registerBulkRoutes(api chi.Router, state *service.AppState) {
	api.Post("/objects/bulk", apiWithCSRF(state, apiBulkObjects(state)))
	api.Post("/assets/bulk", apiWithCSRF(state, apiBulkAssets(state)))
}
