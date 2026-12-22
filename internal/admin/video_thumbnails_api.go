package admin

// Video thumbnail API (editor-style video renditions): configs are
// administered like image thumbnails; renditions render in the
// background and are delivered per asset.

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func videoConfigPayload(config core.VideoThumbnailConfig) map[string]any {
	return map[string]any{
		"id":                  config.ID,
		"name":                config.Name,
		"group":               config.GroupName,
		"group_name":          config.GroupName,
		"description":         config.Description,
		"width":               config.Width,
		"height":              config.Height,
		"mode":                config.Mode,
		"format":              config.Format,
		"quality":             config.Quality,
		"high_resolution":     config.HighResolution,
		"frame_time":          config.FrameTime,
		"poster_format":       config.PosterFormat,
		"responsive":          config.Responsive,
		"responsive_variants": config.ResponsiveVariants,
		"preserve_color":      config.PreserveColor,
		"preserve_metadata":   config.PreserveMetadata,
	}
}

func apiListVideoThumbnailConfigs(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		if state.VideoThumbnails == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Video thumbnails not available.", nil)
			return
		}
		configs, err := state.VideoThumbnails.List(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(configs))
		for _, config := range configs {
			rows = append(rows, videoConfigPayload(config))
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func apiCreateVideoThumbnailConfig(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.VideoThumbnails == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Video thumbnails not available.", nil)
			return
		}
		var request struct {
			Name               string                        `json:"name"`
			GroupName          string                        `json:"group_name"`
			Group              string                        `json:"group"`
			Description        string                        `json:"description"`
			Width              int                           `json:"width"`
			Height             int                           `json:"height"`
			Mode               string                        `json:"mode"`
			Format             string                        `json:"format"`
			Quality            int                           `json:"quality"`
			HighResolution     float64                       `json:"high_resolution"`
			FrameTime          float64                       `json:"frame_time"`
			PosterFormat       string                        `json:"poster_format"`
			Responsive         bool                          `json:"responsive"`
			ResponsiveVariants []core.VideoResponsiveVariant `json:"responsive_variants"`
			PreserveColor      bool                          `json:"preserve_color"`
			PreserveMetadata   bool                          `json:"preserve_metadata"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		groupName := request.GroupName
		if groupName == "" {
			groupName = request.Group
		}
		config, err := state.VideoThumbnails.Create(r.Context(), access, core.VideoThumbnailConfig{
			Name:               request.Name,
			GroupName:          groupName,
			Description:        request.Description,
			Width:              request.Width,
			Height:             request.Height,
			Mode:               request.Mode,
			Format:             request.Format,
			Quality:            request.Quality,
			HighResolution:     request.HighResolution,
			FrameTime:          request.FrameTime,
			PosterFormat:       request.PosterFormat,
			Responsive:         request.Responsive,
			ResponsiveVariants: request.ResponsiveVariants,
			PreserveColor:      request.PreserveColor,
			PreserveMetadata:   request.PreserveMetadata,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		followAllVideoThumbnails(r.Context(), state, access.UserID)
		writeJSON(w, http.StatusCreated, videoConfigPayload(config))
	}
}

func apiUpdateVideoThumbnailConfig(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.VideoThumbnails == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Video thumbnails not available.", nil)
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Name               string                        `json:"name"`
			GroupName          string                        `json:"group_name"`
			Group              string                        `json:"group"`
			Description        string                        `json:"description"`
			Width              int                           `json:"width"`
			Height             int                           `json:"height"`
			Mode               string                        `json:"mode"`
			Format             string                        `json:"format"`
			Quality            int                           `json:"quality"`
			HighResolution     float64                       `json:"high_resolution"`
			FrameTime          float64                       `json:"frame_time"`
			PosterFormat       string                        `json:"poster_format"`
			Responsive         *bool                         `json:"responsive"`
			ResponsiveVariants []core.VideoResponsiveVariant `json:"responsive_variants"`
			PreserveColor      *bool                         `json:"preserve_color"`
			PreserveMetadata   *bool                         `json:"preserve_metadata"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		groupName := request.GroupName
		if groupName == "" {
			groupName = request.Group
		}
		config := core.VideoThumbnailConfig{
			ID:                 id,
			Name:               request.Name,
			GroupName:          groupName,
			Description:        request.Description,
			Width:              request.Width,
			Height:             request.Height,
			Mode:               request.Mode,
			Format:             request.Format,
			Quality:            request.Quality,
			HighResolution:     request.HighResolution,
			FrameTime:          request.FrameTime,
			PosterFormat:       request.PosterFormat,
			ResponsiveVariants: request.ResponsiveVariants,
		}
		if request.Responsive != nil {
			config.Responsive = *request.Responsive
		}
		if request.PreserveColor != nil {
			config.PreserveColor = *request.PreserveColor
		}
		if request.PreserveMetadata != nil {
			config.PreserveMetadata = *request.PreserveMetadata
		}
		updated, err := state.VideoThumbnails.Update(r.Context(), access, config)
		if err != nil {
			respondError(w, r, err)
			return
		}
		followAllVideoThumbnails(r.Context(), state, access.UserID)
		writeJSON(w, http.StatusOK, videoConfigPayload(updated))
	}
}

func apiDeleteVideoThumbnailConfig(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.VideoThumbnails == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Video thumbnails not available.", nil)
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		if err := state.VideoThumbnails.Delete(r.Context(), access, id); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// apiListAssetVideoRenditions returns the rendition status of one
// asset under one config (studio progress view).
func apiListAssetVideoRenditions(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.VideoThumbnails == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Video thumbnails not available.", nil)
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		configName := chi.URLParam(r, "config")
		renditions, err := state.VideoThumbnails.Renditions(r.Context(), access, id, configName)
		if err != nil {
			respondError(w, r, err)
			return
		}
		// A status read must not start renders: the delivery paths
		// queue missing renditions per asset (ensureQueued).
		rows := make([]map[string]any, 0, len(renditions))
		for _, rendition := range renditions {
			rows = append(rows, map[string]any{
				"id":          rendition.ID,
				"asset_id":    rendition.AssetID,
				"config_name": rendition.ConfigName,
				"variant":     rendition.Variant,
				"media":       rendition.Media,
				"format":      rendition.Format,
				"width":       rendition.Width,
				"height":      rendition.Height,
				"status":      rendition.Status,
				"error":       localize(r, rendition.Error),
				"size_bytes":  rendition.SizeBytes,
				"has_poster":  rendition.PosterKey != "",
			})
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// apiRenderAssetVideo enqueues the background rendering of all
// renditions of one asset under one config.
func apiRenderAssetVideo(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.VideoThumbnails == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Video thumbnails not available.", nil)
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		configName := chi.URLParam(r, "config")
		variant := -1
		if raw := r.URL.Query().Get("variant"); raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid variant.", nil)
				return
			}
			variant = value
		}
		var jobID string
		var err error
		if variant < 0 {
			jobID, err = state.VideoThumbnails.EnqueueRendered(r.Context(), access, userID, id, configName)
		} else {
			jobID, err = state.VideoThumbnails.EnqueueOne(r.Context(), access, userID, id, configName, variant)
		}
		if err != nil {
			respondError(w, r, err)
			return
		}
		payload := map[string]any{"status": "queued", "config": configName, "variant": variant}
		if jobID != "" {
			payload["job_id"] = jobID
		}
		writeJSON(w, http.StatusAccepted, payload)
	}
}

// apiAssetVideoRendition delivers one rendered video rendition.
func apiAssetVideoRendition(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.VideoThumbnails == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Video thumbnails not available.", nil)
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		configName := chi.URLParam(r, "config")
		variant := -1
		if raw := r.URL.Query().Get("variant"); raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid variant.", nil)
				return
			}
			variant = value
		}
		mimeType, _, reader, err := state.VideoThumbnails.OpenRendition(r.Context(), access, id, configName, variant)
		if err != nil {
			respondError(w, r, err)
			return
		}
		defer func() { _ = reader.Close() }()
		w.Header().Set("Content-Type", mimeType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.WriteHeader(http.StatusOK)
		_, _ = copyReader(w, reader)
	}
}

// apiAssetVideoPoster delivers the poster frame of one rendition.
func apiAssetVideoPoster(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.VideoThumbnails == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "Video thumbnails not available.", nil)
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		configName := chi.URLParam(r, "config")
		variant := -1
		if raw := r.URL.Query().Get("variant"); raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid variant.", nil)
				return
			}
			variant = value
		}
		mimeType, reader, err := state.VideoThumbnails.OpenPoster(r.Context(), access, id, configName, variant)
		if err != nil {
			respondError(w, r, err)
			return
		}
		defer func() { _ = reader.Close() }()
		w.Header().Set("Content-Type", mimeType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.WriteHeader(http.StatusOK)
		_, _ = copyReader(w, reader)
	}
}
