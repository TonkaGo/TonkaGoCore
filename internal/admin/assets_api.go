package admin

// JSON API of the assets (ARCHITECTURE.md §8, Phase 3).

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/httpsec"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// assetMap serializes an asset with snake_case API fields.
func assetMap(asset core.Asset) map[string]any {
	metadata := any(nil)
	if len(asset.Metadata) > 0 {
		metadata = json.RawMessage(asset.Metadata)
	}
	return map[string]any{
		"id":          asset.ID,
		"parent_id":   asset.ParentID,
		"filename":    asset.Filename,
		"path":        asset.Path,
		"type":        asset.Type,
		"mime_type":   asset.MimeType,
		"size_bytes":  asset.SizeBytes,
		"checksum":    asset.Checksum,
		"width":       asset.Width,
		"height":      asset.Height,
		"metadata":    metadata,
		"child_count": asset.ChildCount,
		"sort_index":  asset.SortIndex,
		"updated_at":  asset.UpdatedAt,
	}
}

// assetDetail is assetMap with the other files that have the same content.
func assetDetail(r *http.Request, state *service.AppState, access core.UserAccess, asset core.Asset) map[string]any {
	row := assetMap(asset)
	duplicates := []map[string]any{}
	same, err := state.Assets.Duplicates(r.Context(), access, asset)
	if err != nil {
		// Only a hint: the file itself was read or stored.
		slog.WarnContext(r.Context(), "asset duplicates unavailable", "asset", asset.ID, "error", err)
	}
	for _, other := range same {
		duplicates = append(duplicates, map[string]any{"id": other.ID, "path": other.Path})
	}
	row["duplicates"] = duplicates
	return row
}

func apiListAssets(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if query := r.URL.Query().Get("q"); query != "" {
			matched, err := state.Assets.Search(r.Context(), access, query)
			if err != nil {
				respondError(w, r, err)
				return
			}
			rows := make([]map[string]any, 0, len(matched))
			for _, asset := range matched {
				rows = append(rows, assetMap(asset))
			}
			writeJSON(w, http.StatusOK, rows)
			return
		}
		if raw := r.URL.Query().Get("parent_id"); raw != "" {
			parentID, err := parseIDString(raw)
			if err != nil {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid parent_id.", nil)
				return
			}
			nodes, err := state.Assets.ListChildren(r.Context(), access, parentID)
			if err != nil {
				respondError(w, r, err)
				return
			}
			rows := make([]map[string]any, 0, len(nodes))
			for _, asset := range nodes {
				rows = append(rows, assetMap(asset))
			}
			writeJSON(w, http.StatusOK, rows)
			return
		}
		nodes, err := state.Assets.ListRoots(r.Context(), access)
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(nodes))
		for _, asset := range nodes {
			rows = append(rows, assetMap(asset))
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// parseIDString parses a decimal query id.
func parseIDString(raw string) (int64, error) {
	var value int64
	var digit int
	for _, c := range []byte(raw) {
		if c < '0' || c > '9' {
			return 0, errors.New("invalid id")
		}
		digit = int(c - '0')
		value = value*10 + int64(digit)
	}
	if value < 1 {
		return 0, errors.New("invalid id")
	}
	return value, nil
}

func apiCreateAsset(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Kind     string `json:"kind"`
			Filename string `json:"filename"`
			ParentID *int64 `json:"parent_id"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		asset, err := state.Assets.CreateFolder(r.Context(), access, userID, request.ParentID, request.Filename)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, assetMap(asset))
	}
}

func apiUploadAsset(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		// Upload limits: 64 MiB per file.
		r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Upload too large or invalid.", nil)
			return
		}
		defer func() { _ = r.MultipartForm.RemoveAll() }()
		file, header, err := r.FormFile("file")
		if err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Field “file” is missing.", nil)
			return
		}
		defer func() { _ = file.Close() }()
		filename := header.Filename

		var parentID *int64
		if raw := r.FormValue("parent_id"); raw != "" {
			parsed, err := parseIDString(raw)
			if err != nil {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid parent_id.", nil)
				return
			}
			parentID = &parsed
		}

		asset, err := state.Assets.Upload(r.Context(), access, userID, parentID, filename, file)
		if err != nil {
			respondError(w, r, err)
			return
		}
		followVideoProbe(r.Context(), state, false, asset.ID)
		writeJSON(w, http.StatusCreated, assetDetail(r, state, access, asset))
	}
}

// apiAssetGrid serves the studio asset grid: all assets recursively,
// search/type filter, order and pagination.
func apiAssetGrid(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		query := r.URL.Query()
		page, _ := strconv.Atoi(query.Get("page"))
		perPage, _ := strconv.Atoi(query.Get("per_page"))
		var folderID *int64
		if query.Has("parent_id") {
			id, err := parseIDString(query.Get("parent_id"))
			if err != nil || id < 1 {
				respondError(w, r, core.ErrInvalid)
				return
			}
			folderID = &id
		}
		var tagID int64
		if raw := query.Get("tag"); raw != "" {
			id, err := parseIDString(raw)
			if err != nil {
				respondError(w, r, core.ErrInvalid)
				return
			}
			tagID = id
		}
		grid, err := state.Assets.Grid(r.Context(), access, core.AssetGridFilter{
			FolderID: folderID, Query: truncateRunes(query.Get("q"), 200), Type: query.Get("type"), TagID: tagID,
			Missing: query.Get("missing"), UpdatedFrom: query.Get("updated_from"), UpdatedTo: query.Get("updated_to"),
			Duplicates: query.Get("duplicates") == "true", License: query.Get("license"),
			Sort: query.Get("sort"), Direction: query.Get("dir"), Page: page, PerPage: perPage,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(grid.Items))
		for _, asset := range grid.Items {
			row := assetMap(asset)
			if asset.Usage != nil {
				row["usage"] = map[string]any{
					"size_bytes":    asset.Usage.SizeBytes,
					"version_count": asset.Usage.VersionCount,
					"storage_bytes": asset.Usage.StorageBytes,
					"linked":        asset.Usage.Linked,
				}
			}
			rows = append(rows, row)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"items":    rows,
			"page":     grid.Page,
			"per_page": grid.PerPage,
			"total":    grid.Total,
			"pages":    grid.Pages,
		})
	}
}

func apiGetAsset(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		asset, err := state.Assets.Get(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if asset == nil {
			writeAPIError(w, r, http.StatusNotFound, "not_found", "Not found.", nil)
			return
		}
		writeJSON(w, http.StatusOK, assetDetail(r, state, access, *asset))
	}
}

func apiAssetContent(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		asset, reader, err := state.Assets.OpenContent(r.Context(), access, id)
		if err != nil {
			if errors.Is(err, io.EOF) {
				writeAPIError(w, r, http.StatusNotFound, "not_found", "Not found.", nil)
				return
			}
			respondError(w, r, err)
			return
		}
		defer func() { _ = reader.Close() }()
		httpsec.AssetHeaders(w.Header(), asset.MimeType, asset.Filename, r.URL.Query().Get("download") == "1")
		w.Header().Set("ETag", `"`+asset.Checksum+`"`)
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, reader)
	}
}

func apiAssetVersions(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		versions, err := state.Assets.History(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(versions))
		for _, version := range versions {
			rows = append(rows, map[string]any{
				"version":    version.Version,
				"original":   version.Original(),
				"kind":       version.Kind,
				"checksum":   version.Checksum,
				"size_bytes": version.SizeBytes,
				"width":      version.Width,
				"height":     version.Height,
				"created_at": version.CreatedAt,
				"user_id":    version.UserID,
			})
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// apiDeleteAssetVersion removes one version of a file. An original needs
// ?original=true, so that nobody deletes it by mistake.
func apiDeleteAssetVersion(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		confirmed := r.URL.Query().Get("original") == "true"
		apiDeleteVersion(state, func(ctx context.Context, access core.UserAccess, userID, id int64, number int) error {
			return state.Assets.DeleteVersion(ctx, access, userID, id, number, confirmed)
		})(w, r)
	}
}

// apiAssetVersionContent serves one version's binary for the
// history preview (authenticated; view right via the service).
func apiAssetVersionContent(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		number, err := strconv.Atoi(chi.URLParam(r, "version"))
		if err != nil || number < 0 {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid version.", nil)
			return
		}
		asset, err := state.Assets.Get(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		version, reader, err := state.Assets.OpenVersionContent(r.Context(), access, id, number)
		if err != nil {
			respondError(w, r, err)
			return
		}
		defer func() { _ = reader.Close() }()
		// Content-Type from the version bytes themselves: after a
		// replace the current asset MIME may not match this version.
		buffered := bufio.NewReader(reader)
		head, _ := buffered.Peek(512)
		mimeType := http.DetectContentType(head)
		if mimeType == "" || mimeType == "application/octet-stream" {
			if asset != nil {
				mimeType = asset.MimeType
			}
		}
		name := "download"
		if asset != nil && asset.Filename != "" {
			name = asset.Filename
		}
		httpsec.AssetHeaders(w.Header(), mimeType, name, false)
		w.Header().Set("ETag", `"`+version.Checksum+`"`)
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, buffered)
	}
}

// apiRestoreAssetVersion writes one old version back as a new
// current version (the restore itself stays undoable).
func apiRestoreAssetVersion(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		number, err := strconv.Atoi(chi.URLParam(r, "version"))
		if err != nil || number < 0 {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid version.", nil)
			return
		}
		asset, err := state.Assets.RestoreVersion(r.Context(), access, userID, id, number)
		if err != nil {
			respondError(w, r, err)
			return
		}
		followVideoProbe(r.Context(), state, true, asset.ID)
		followVideoThumbnails(r.Context(), state, userID, id)
		followThumbnails(r.Context(), state, id)
		writeJSON(w, http.StatusOK, map[string]any{"id": asset.ID, "path": asset.Path})
	}
}

func apiUpdateAssetMetadata(state *service.AppState) http.HandlerFunc {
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
			Metadata json.RawMessage `json:"metadata"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		asset, err := state.Assets.UpdateMetadata(r.Context(), access, userID, id, request.Metadata)
		if err != nil {
			respondError(w, r, err)
			return
		}
		followThumbnails(r.Context(), state, id)
		writeJSON(w, http.StatusOK, assetMap(asset))
	}
}

func apiDeleteAsset(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		asset, err := state.Assets.Get(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if asset == nil {
			respondError(w, r, core.ErrNotFound)
			return
		}
		deleteWithDependencies(state, w, r, core.ElementKindAsset, id, asset.Path, access, func() error {
			return state.Assets.Delete(r.Context(), access, id)
		})
	}
}

// apiClearAssetThumbnails deletes the generated preview images of
// an asset (image thumbnails or video renditions/posters) so they
// regenerate from the current file on the next request.
func apiClearAssetThumbnails(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		if err := state.Assets.ClearThumbnails(r.Context(), access, id); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// assetSharesPerHour is how often one user may share assets in an hour.
const assetSharesPerHour = 60

// apiShareAsset sends inbox notifications about an asset to the
// named users (share via notification).
func apiShareAsset(state *service.AppState) http.HandlerFunc {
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
			Usernames []string `json:"usernames"`
			Message   string   `json:"message"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if len(request.Usernames) == 0 || len(request.Usernames) > 50 {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "usernames are required (max. 50).", nil)
			return
		}
		// The answer names unknown users, so the number of calls is limited:
		// nobody can try user names or flood inboxes without end.
		if state.FormLimits != nil && !access.IsAdmin {
			allowed, _, err := state.FormLimits.Consume(r.Context(), "asset-share:"+strconv.FormatInt(access.UserID, 10), assetSharesPerHour, 3600)
			if err != nil {
				respondError(w, r, err)
				return
			}
			if !allowed {
				writeAPIError(w, r, http.StatusTooManyRequests, "too_many_requests", "Too many shares. Try again later.", nil)
				return
			}
		}
		sent, missing, err := state.Assets.ShareAsset(r.Context(), access, id, request.Usernames, request.Message)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if missing == nil {
			missing = []string{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"sent": sent, "missing": missing})
	}
}
