package admin

// Thumbnail and image edit API (ARCHITECTURE.md §8, Phase 3).

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/httpsec"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// apiAssetThumb renders a thumbnail by config name; cached in the
// storage, ETag from the full rendition key.
func apiAssetThumb(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		config, err := state.Thumbnails.GetByName(r.Context(), chi.URLParam(r, "config"))
		if err != nil {
			respondError(w, r, err)
			return
		}
		if config == nil {
			writeAPIError(w, http.StatusNotFound, "not_found", "Unbekannte Thumbnail-Konfiguration.", nil)
			return
		}
		region, err := service.ParseThumbnailRegion(state.Config.SessionSecret, id, config.Name, r.URL.Query())
		if err != nil {
			respondError(w, r, err)
			return
		}
		key, mimeType, reader, err := state.Assets.ThumbnailRegion(r.Context(), access, id, *config, region)
		if err != nil {
			respondError(w, r, err)
			return
		}
		defer func() { _ = reader.Close() }()
		w.Header().Set("Content-Type", mimeType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if httpsec.ThumbnailNotModified(w, r, key) {
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = copyReader(w, reader)
	}
}

// apiAssetDownloadVariant renders a one-off custom download variant
// (editor-style download panel): width/height/mode/format/quality
// come from the query, the result is delivered as an attachment
// named after the asset. Images only (non-images render the
// original through the content endpoint instead).
func apiAssetDownloadVariant(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		query := r.URL.Query()
		width, err := strconv.Atoi(query.Get("width"))
		if err != nil || width < 1 {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige Download-Breite.", nil)
			return
		}
		height, err := strconv.Atoi(query.Get("height"))
		if err != nil || height < 1 {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige Download-Höhe.", nil)
			return
		}
		mode := query.Get("mode")
		if mode == "" {
			mode = core.ThumbnailModeFit
		}
		format := query.Get("format")
		if format == "" {
			format = core.ThumbnailFormatAuto
		}
		quality := 82
		if raw := query.Get("quality"); raw != "" {
			quality, err = strconv.Atoi(raw)
			if err != nil {
				writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige Download-Qualität.", nil)
				return
			}
		}
		asset, err := state.Assets.Get(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		if asset == nil {
			writeAPIError(w, http.StatusNotFound, "not_found", "Asset nicht gefunden.", nil)
			return
		}
		if asset.Type != core.AssetTypeImage {
			writeAPIError(w, http.StatusConflict, "conflict", "Nur Bilder haben Varianten-Downloads; für andere Dateien das Original herunterladen.", nil)
			return
		}
		_, mimeType, reader, err := state.Assets.DownloadVariant(r.Context(), access, id, width, height, mode, format, quality)
		if err != nil {
			respondError(w, r, err)
			return
		}
		defer func() { _ = reader.Close() }()
		stem := strings.TrimSuffix(asset.Filename, filepath.Ext(asset.Filename))
		filename := fmt.Sprintf("%s-%dx%d%s", stem, width, height, downloadExtension(mimeType))
		w.Header().Set("Content-Type", mimeType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.WriteHeader(http.StatusOK)
		_, _ = copyReader(w, reader)
	}
}

func downloadExtension(mimeType string) string {
	switch mimeType {
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "image/tiff":
		return ".tiff"
	case "image/avif":
		return ".avif"
	default:
		return ".jpg"
	}
}

func apiEditAssetImage(state *service.AppState) http.HandlerFunc {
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
			Rotate int     `json:"rotate"`
			CropX  int     `json:"crop_x"`
			CropY  int     `json:"crop_y"`
			CropW  int     `json:"crop_w"`
			CropH  int     `json:"crop_h"`
			Width  int     `json:"width"`
			Height int     `json:"height"`
			FocusX float64 `json:"focus_x"`
			FocusY float64 `json:"focus_y"`
			FlipH  bool    `json:"flip_h"`
			FlipV  bool    `json:"flip_v"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		asset, err := state.Assets.EditImage(r.Context(), access, userID, id, core.ImageEditOperation{
			Rotate: request.Rotate,
			CropX:  request.CropX,
			CropY:  request.CropY,
			CropW:  request.CropW,
			CropH:  request.CropH,
			Width:  request.Width,
			Height: request.Height,
			FocusX: request.FocusX,
			FocusY: request.FocusY,
			FlipH:  request.FlipH,
			FlipV:  request.FlipV,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		followThumbnails(r.Context(), state, id)
		writeJSON(w, http.StatusOK, assetMap(asset))
	}
}

func apiListThumbnailConfigs(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		configs, err := state.Thumbnails.List(r.Context())
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(configs))
		for _, config := range configs {
			rows = append(rows, map[string]any{
				"id":                 config.ID,
				"name":               config.Name,
				"group":              config.GroupName,
				"description":        config.Description,
				"width":              config.Width,
				"height":             config.Height,
				"mode":               config.Mode,
				"format":             config.Format,
				"quality":            config.Quality,
				"high_resolution":    config.HighResolution,
				"transformations":    config.Transformations,
				"pipeline_only":      config.PipelineOnly,
				"responsive":         config.Responsive,
				"preserve_color":     config.PreserveColor,
				"force_icc":          config.ForceICC,
				"preserve_metadata":  config.PreserveMetadata,
				"use_cropbox":        config.UseCropbox,
				"preserve_animation": config.PreserveAnimation,
				"downloadable":       config.Downloadable,
				"rasterize_svg":      config.RasterizeSVG,
			})
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func apiCreateThumbnailConfig(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Name              string                            `json:"name"`
			GroupName         *string                           `json:"group"`
			Description       *string                           `json:"description"`
			Width             int                               `json:"width"`
			Height            int                               `json:"height"`
			Mode              string                            `json:"mode"`
			Format            string                            `json:"format"`
			Quality           int                               `json:"quality"`
			HighResolution    float64                           `json:"high_resolution"`
			Transformations   []core.ThumbnailTransform         `json:"transformations"`
			PipelineOnly      *bool                             `json:"pipeline_only"`
			Responsive        []core.ThumbnailResponsiveVariant `json:"responsive"`
			PreserveColor     bool                              `json:"preserve_color"`
			ForceICC          bool                              `json:"force_icc"`
			PreserveMetadata  bool                              `json:"preserve_metadata"`
			UseCropbox        bool                              `json:"use_cropbox"`
			PreserveAnimation *bool                             `json:"preserve_animation"`
			Downloadable      bool                              `json:"downloadable"`
			RasterizeSVG      bool                              `json:"rasterize_svg"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		config, err := state.Thumbnails.Create(r.Context(), access, core.ThumbnailConfig{
			Name:              request.Name,
			GroupName:         request.GroupName,
			Description:       request.Description,
			Width:             request.Width,
			Height:            request.Height,
			Mode:              request.Mode,
			Format:            request.Format,
			Quality:           request.Quality,
			HighResolution:    request.HighResolution,
			Transformations:   request.Transformations,
			PipelineOnly:      request.PipelineOnly,
			Responsive:        request.Responsive,
			PreserveColor:     request.PreserveColor,
			ForceICC:          request.ForceICC,
			PreserveMetadata:  request.PreserveMetadata,
			UseCropbox:        request.UseCropbox,
			PreserveAnimation: request.PreserveAnimation == nil || *request.PreserveAnimation,
			Downloadable:      request.Downloadable,
			RasterizeSVG:      request.RasterizeSVG,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		followAllThumbnails(r.Context(), state)
		writeJSON(w, http.StatusCreated, map[string]any{"id": config.ID, "name": config.Name})
	}
}

func apiUpdateThumbnailConfig(state *service.AppState) http.HandlerFunc {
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
			GroupName         *string                           `json:"group"`
			Description       *string                           `json:"description"`
			Width             int                               `json:"width"`
			Height            int                               `json:"height"`
			Mode              string                            `json:"mode"`
			Format            string                            `json:"format"`
			Quality           int                               `json:"quality"`
			HighResolution    float64                           `json:"high_resolution"`
			Transformations   []core.ThumbnailTransform         `json:"transformations"`
			PipelineOnly      *bool                             `json:"pipeline_only"`
			Responsive        []core.ThumbnailResponsiveVariant `json:"responsive"`
			PreserveColor     bool                              `json:"preserve_color"`
			ForceICC          bool                              `json:"force_icc"`
			PreserveMetadata  bool                              `json:"preserve_metadata"`
			UseCropbox        bool                              `json:"use_cropbox"`
			PreserveAnimation *bool                             `json:"preserve_animation"`
			Downloadable      bool                              `json:"downloadable"`
			RasterizeSVG      *bool                             `json:"rasterize_svg"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiges JSON.", nil)
			return
		}
		config, err := state.Thumbnails.Update(r.Context(), access, core.ThumbnailConfig{
			ID:                id,
			GroupName:         request.GroupName,
			Description:       request.Description,
			Width:             request.Width,
			Height:            request.Height,
			Mode:              request.Mode,
			Format:            request.Format,
			Quality:           request.Quality,
			HighResolution:    request.HighResolution,
			Transformations:   request.Transformations,
			PipelineOnly:      request.PipelineOnly,
			Responsive:        request.Responsive,
			PreserveColor:     request.PreserveColor,
			ForceICC:          request.ForceICC,
			PreserveMetadata:  request.PreserveMetadata,
			UseCropbox:        request.UseCropbox,
			PreserveAnimation: request.PreserveAnimation != nil && *request.PreserveAnimation,
			Downloadable:      request.Downloadable,
			RasterizeSVG:      request.RasterizeSVG != nil && *request.RasterizeSVG,
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		followAllThumbnails(r.Context(), state)
		writeJSON(w, http.StatusOK, map[string]any{"id": config.ID, "name": config.Name})
	}
}

func apiDeleteThumbnailConfig(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		if err := state.Thumbnails.Delete(r.Context(), access, id); err != nil {
			respondError(w, r, err)
			return
		}
		followAllThumbnails(r.Context(), state)
		w.WriteHeader(http.StatusNoContent)
	}
}

func copyReader(w http.ResponseWriter, reader interface{ Read([]byte) (int, error) }) (int64, error) {
	buffer := make([]byte, 32*1024)
	var total int64
	for {
		n, err := reader.Read(buffer)
		if n > 0 {
			written, writeErr := w.Write(buffer[:n])
			total += int64(written)
			if writeErr != nil {
				return total, writeErr
			}
		}
		if err != nil {
			if err.Error() == "EOF" {
				return total, nil
			}
			return total, err
		}
	}
}
