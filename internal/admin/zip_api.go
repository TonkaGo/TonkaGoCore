package admin

// Zip download (ReferenceCMS style): POST /assets/zip starts a background
// job (Job-Engine) that zips a folder selection or explicit assets;
// GET /assets/zip/{zipId} streams the finished zip from the cache.

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/jobs"
	"github.com/tonkago/tonkago/internal/service"
)

// zipKey builds the cache key of one zip.
func zipKey(zipID string) string {
	return "zips/" + zipID + ".zip"
}

// zipIDPattern guards zip ids in the download URL (12 random bytes
// hex, like the job ids).
var zipIDPattern = regexp.MustCompile(`^[a-f0-9]{24}$`)

// newZipID generates a random hex id for the zip file.
func newZipID() (string, error) {
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("zip id: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

// zipRequest is the start payload.
type zipRequest struct {
	FolderID *int64  `json:"folder_id"` // zip one folder's children
	IDs      []int64 `json:"ids"`       // or an explicit selection
}

// apiZipAssets starts the zip background job; the response carries
// job_id (progress) and zip_id (download once done).
func apiZipAssets(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Jobs == nil {
			writeAPIError(w, http.StatusServiceUnavailable, "unavailable", "Job-Engine nicht aktiv.", nil)
			return
		}
		var body zipRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige Anfrage.", nil)
			return
		}
		if body.FolderID == nil && len(body.IDs) == 0 {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "folder_id oder ids erwartet.", nil)
			return
		}
		zipID, err := newZipID()
		if err != nil {
			respondError(w, r, err)
			return
		}
		jobID, err := state.Jobs.Start("Zip-Download erstellen", func(ctx context.Context, report jobs.Reporter) error {
			zipErr := buildAssetsZip(ctx, state, body.FolderID, body.IDs, zipID, report)
			if state.Notifications != nil {
				title := "Zip-Download fertig"
				message := "Download steht 30 Minuten bereit."
				if zipErr != nil {
					title = "Zip-Download fehlgeschlagen"
					message = zipErr.Error()
				}
				_, _ = state.Notifications.Notify(context.Background(), userID, title, message, "job")
			}
			return zipErr
		})
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"job_id": jobID, "zip_id": zipID})
	}
}

// buildAssetsZip collects the selection and writes the zip into the
// cache (tag zips, TTL 30 min).
func buildAssetsZip(ctx context.Context, state *service.AppState, folderID *int64, ids []int64, zipID string, report jobs.Reporter) error {
	adminAccess := core.UserAccess{IsAdmin: true}
	report(10, "Auswahl lesen")
	var selection []core.Asset
	if folderID != nil {
		children, err := state.Assets.ListChildren(ctx, adminAccess, *folderID)
		if err != nil {
			return err
		}
		selection = children
	} else {
		for _, id := range ids {
			asset, err := state.Assets.Get(ctx, adminAccess, id)
			if err != nil {
				return err
			}
			if asset != nil {
				selection = append(selection, *asset)
			}
		}
	}
	files := []core.Asset{}
	for _, asset := range selection {
		if asset.Type != core.AssetTypeFolder {
			files = append(files, asset)
		}
	}
	if len(files) == 0 {
		return core.ErrNotFound
	}

	report(40, "Dateien lesen")
	buffer := &bytes.Buffer{}
	zipWriter := zip.NewWriter(buffer)
	for index, asset := range files {
		report(40+(70*index)/len(files), asset.Filename)
		_, content, err := state.Assets.OpenContent(ctx, adminAccess, asset.ID)
		if err != nil {
			_ = zipWriter.Close()
			return err
		}
		entry, err := zipWriter.Create(filepathBase(asset.Path))
		if err == nil {
			_, err = io.Copy(entry, content)
		}
		_ = content.Close()
		if err != nil {
			_ = zipWriter.Close()
			return err
		}
	}
	if err := zipWriter.Close(); err != nil {
		return fmt.Errorf("zip close: %w", err)
	}

	report(90, "Ablage")
	if err := state.Cache.Set(ctx, zipKey(zipID), buffer.String(), 30*time.Minute, "zips"); err != nil {
		return err
	}
	report(100, "Fertig")
	return nil
}

// filepathBase is the base name of a path.
func filepathBase(path string) string {
	for index := len(path) - 1; index >= 0; index-- {
		if path[index] == '/' {
			return path[index+1:]
		}
	}
	return path
}

// apiZipDownload streams the finished zip from the cache.
func apiZipDownload(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := apiUser(state, w, r); !ok {
			return
		}
		zipID := chi.URLParam(r, "zipId")
		if zipID == "" || !zipIDPattern.MatchString(zipID) {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige Zip-ID.", nil)
			return
		}
		data, ok, err := state.Cache.Get(r.Context(), zipKey(zipID))
		if err != nil || !ok {
			writeAPIError(w, http.StatusNotFound, "not_found", "Zip nicht gefunden (Job läuft noch?).", nil)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", "attachment; filename=\"tonkago-assets-"+zipID+".zip\"")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(data))
	}
}

// registerZipRoutes adds the zip endpoints.
func registerZipRoutes(api chi.Router, state *service.AppState) {
	api.Post("/assets/zip", apiWithCSRF(state, apiZipAssets(state)))
	api.Get("/assets/zip/{zipId}", apiZipDownload(state))
}
