package admin

// Zip download (editor-style): POST /assets/zip starts a background
// job (Job-Engine) that zips a folder selection or explicit assets;
// GET /assets/zip/{zipId} streams the finished zip from disk.

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/jobs"
	"github.com/TonkaGo/TonkaGoCore/internal/messages"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// zipDir is where finished zip archives live on disk (under the
// data dir's cache): selections are capped at 1 GiB, so the archive
// must never be materialized in memory (the string cache used to
// hold the whole zip). Downloads stream from the file; archives
// older than the 30-minute download window are swept on the next
// zip build.
func zipDir(dataDir string) string {
	return filepath.Join(dataDir, "cache", "zips")
}

// zipFilePath is the on-disk path of one finished zip. The owner's user
// id is part of the name: only the user who built it can download it.
func zipFilePath(dataDir string, userID int64, zipID string) string {
	return filepath.Join(zipDir(dataDir), fmt.Sprintf("%d-%s.zip", userID, zipID))
}

// activeZipBuilds holds the users with a running zip build.
var activeZipBuilds sync.Map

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
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if state.Jobs == nil {
			writeAPIError(w, r, http.StatusServiceUnavailable, "unavailable", "The job engine is not enabled.", nil)
			return
		}
		var body zipRequest
		if err := decodeJSON(r, &body); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid request.", nil)
			return
		}
		if body.FolderID == nil && len(body.IDs) == 0 {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "folder_id or ids expected.", nil)
			return
		}
		if len(body.IDs) > 10000 {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Too many IDs (max. 10000).", nil)
			return
		}
		// Repeated ids would add the same file again and again.
		seen := make(map[int64]bool, len(body.IDs))
		unique := body.IDs[:0]
		for _, id := range body.IDs {
			if !seen[id] {
				seen[id] = true
				unique = append(unique, id)
			}
		}
		body.IDs = unique
		zipID, err := newZipID()
		if err != nil {
			respondError(w, r, err)
			return
		}
		// One running zip build per user: each may write up to 1 GiB.
		if _, busy := activeZipBuilds.LoadOrStore(userID, struct{}{}); busy {
			writeAPIError(w, r, http.StatusTooManyRequests, "busy", "A zip download is already running.", nil)
			return
		}
		language := messageLanguage(r)
		jobID, err := state.Jobs.StartOwned(userID, "Create zip download", func(ctx context.Context, report jobs.Reporter) error {
			defer activeZipBuilds.Delete(userID)
			zipErr := buildAssetsZip(ctx, state, access, body.FolderID, body.IDs, zipFilePath(state.Config.DataDir, userID, zipID), report)
			if state.Notifications != nil {
				title := "Zip download ready"
				message := "The download is available for 30 minutes."
				if zipErr != nil {
					title = "Zip download failed"
					message = zipErr.Error()
				}
				_, _ = state.Notifications.Notify(context.Background(), userID, messages.Localize(language, title), messages.Localize(language, message), "job")
			}
			return zipErr
		})
		if err != nil {
			activeZipBuilds.Delete(userID)
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"job_id": jobID, "zip_id": zipID})
	}
}

// buildAssetsZip collects the selection and writes the zip into the
// cache (tag zips, TTL 30 min).
func buildAssetsZip(ctx context.Context, state *service.AppState, access core.UserAccess, folderID *int64, ids []int64, targetPath string, report jobs.Reporter) error {
	report(10, "Read selection")
	var selection []core.Asset
	if folderID != nil {
		children, err := state.Assets.ListChildren(ctx, access, *folderID)
		if err != nil {
			return err
		}
		selection = children
	} else {
		for _, id := range ids {
			asset, err := state.Assets.Get(ctx, access, id)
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
	if len(files) > 10000 {
		return fmt.Errorf("%w: too many files (max. 10000)", core.ErrInvalid)
	}
	var totalBytes int64
	for _, asset := range files {
		totalBytes += asset.SizeBytes
	}
	if totalBytes > 1<<30 {
		return fmt.Errorf("%w: Selection too large (max. 1 GiB)", core.ErrInvalid)
	}

	report(40, "Read files")
	_, _ = state.SweepTemps(ctx, "cache/zips")
	// Stream to a temp file in the zip dir instead of buffering
	// the whole archive in memory (selections are capped at
	// 1 GiB above); the finished archive is renamed into place.
	if err := os.MkdirAll(zipDir(state.Config.DataDir), 0o750); err != nil {
		return fmt.Errorf("zip dir: %w", err)
	}
	tmpFile, err := os.CreateTemp(zipDir(state.Config.DataDir), "build-*.zip")
	if err != nil {
		return fmt.Errorf("zip temp file: %w", err)
	}
	defer func() { _ = os.Remove(tmpFile.Name()) }()
	zipWriter := zip.NewWriter(tmpFile)
	for index, asset := range files {
		report(40+(70*index)/len(files), asset.Filename)
		_, content, err := state.Assets.OpenContent(ctx, access, asset.ID)
		if err != nil {
			_ = zipWriter.Close()
			_ = tmpFile.Close()
			return err
		}
		entry, err := zipWriter.Create(filepathBase(asset.Path))
		if err == nil {
			_, err = io.Copy(entry, content)
		}
		_ = content.Close()
		if err != nil {
			_ = zipWriter.Close()
			_ = tmpFile.Close()
			return err
		}
	}
	if err := zipWriter.Close(); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("zip close: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("zip close: %w", err)
	}

	report(90, "Store the archive")
	_ = os.Remove(targetPath)
	if err := os.Rename(tmpFile.Name(), targetPath); err != nil {
		return fmt.Errorf("zip store: %w", err)
	}
	// The deferred remove of the temp path is now a no-op (renamed).
	_ = os.Chmod(targetPath, 0o600)
	report(100, "Done")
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
		userID, _, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		zipID := chi.URLParam(r, "zipId")
		if zipID == "" || !zipIDPattern.MatchString(zipID) {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid zip ID.", nil)
			return
		}
		// Stream from disk: the archive may be up to 1 GiB and
		// must not be loaded into memory here either.
		file, err := os.Open(zipFilePath(state.Config.DataDir, userID, zipID))
		if err != nil {
			writeAPIError(w, r, http.StatusNotFound, "not_found", "Zip not found (job still running?).", nil)
			return
		}
		defer func() { _ = file.Close() }()
		info, err := file.Stat()
		if err != nil {
			writeAPIError(w, r, http.StatusNotFound, "not_found", "Zip not found (job still running?).", nil)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", "attachment; filename=\"tonkago-assets-"+zipID+".zip\"")
		w.Header().Set("Content-Length", fmt.Sprintf("%d", info.Size()))
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, file)
	}
}

// registerZipRoutes adds the zip endpoints.
func registerZipRoutes(api chi.Router, state *service.AppState) {
	api.Post("/assets/zip", apiWithCSRF(state, apiZipAssets(state)))
	api.Get("/assets/zip/{zipId}", apiZipDownload(state))
}
