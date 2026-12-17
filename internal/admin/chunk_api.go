package admin

// Chunked upload (editor-style) for large files: the studio uploads
// chunks in order (POST with session id, index, file field) and
// finalizes with ?complete=1 — the assembled file runs through the
// normal upload path (content-based type detection, limits).

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
)

// maxChunkedUploadBytes caps one assembled chunked upload (the
// direct multipart endpoint stays at 64 MiB).
const maxChunkedUploadBytes int64 = 10 << 30

var (
	errChunkChecksumMismatch = errors.New("chunk-Prüfsumme stimmt nicht überein")
	errChunkGap              = errors.New("fehlende Chunks")
	errChunkTooLarge         = errors.New("chunk überschreitet die maximale Upload-Größe")
)

// chunkSessionPattern guards the temp dir name.
var chunkSessionPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,64}$`)

// chunkIndexPattern guards the chunk index.
var chunkIndexPattern = regexp.MustCompile(`^[0-9]{1,6}$`)

// chunkDir is the temp directory for chunk sessions under the data dir.
func chunkDir(dataDir, session string) string {
	return filepath.Join(dataDir, "cache", "chunks", session)
}

// chunkSessionOwnerID reads the owner marker of a chunk session.
func chunkSessionOwnerID(dir string) (int64, bool) {
	raw, err := os.ReadFile(filepath.Join(dir, "owner"))
	if err != nil {
		return 0, false
	}
	id, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil || id < 1 {
		return 0, false
	}
	return id, true
}

// bindChunkSession records the uploading user on first contact and
// rejects sessions owned by somebody else (core.ErrForbidden).
func bindChunkSession(dir string, userID int64) error {
	if ownerID, exists := chunkSessionOwnerID(dir); exists {
		if ownerID != userID {
			return core.ErrForbidden
		}
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "owner"), []byte(strconv.FormatInt(userID, 10)), 0o600)
}

// apiAssetChunkUpload receives one chunk of a chunked upload.
func apiAssetChunkUpload(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionAssetsUpload) {
			writeAPIError(w, http.StatusForbidden, "forbidden", "Keine Berechtigung.", nil)
			return
		}
		session := r.URL.Query().Get("session")
		if !chunkSessionPattern.MatchString(session) {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige Session-ID.", nil)
			return
		}
		if err := bindChunkSession(chunkDir(state.Config.DataDir, session), userID); err != nil {
			if errors.Is(err, core.ErrForbidden) {
				writeAPIError(w, http.StatusForbidden, "forbidden", "Chunk-Session gehört zu einem anderen Benutzer.", nil)
				return
			}
			respondError(w, r, err)
			return
		}
		complete := r.URL.Query().Get("complete") == "1"
		// Body limits are installed BEFORE any form parsing: chunk
		// parts may carry up to 65 MiB, the finalize call only small
		// form fields.
		bodyLimit := int64(65 << 20)
		if complete {
			bodyLimit = 1 << 20
		}
		r.Body = http.MaxBytesReader(w, r.Body, bodyLimit)
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Upload zu groß oder ungültig.", nil)
			return
		}
		defer func() { _ = r.MultipartForm.RemoveAll() }()
		// The parent goes with every chunk (the final call performs the
		// upload).
		var parentID *int64
		if raw := r.FormValue("parent_id"); raw != "" {
			parsed, err := parseIDString(raw)
			if err != nil {
				writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige parent_id.", nil)
				return
			}
			parentID = &parsed
		}
		dir := chunkDir(state.Config.DataDir, session)

		if !complete {
			sweepStaleChunkSessions(state.Config.DataDir, session)
			file, header, err := r.FormFile("file")
			if err != nil {
				writeAPIError(w, http.StatusBadRequest, "bad_request", "Feld file fehlt.", nil)
				return
			}
			defer func() { _ = file.Close() }()
			index := r.FormValue("index")
			if !chunkIndexPattern.MatchString(index) {
				writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiger Index.", nil)
				return
			}
			numericIndex, indexErr := strconv.Atoi(index)
			if indexErr != nil || numericIndex > 9999 {
				writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültiger Index.", nil)
				return
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				respondError(w, r, err)
				return
			}
			// Enforce the assembled-size cap while streaming, not
			// only at finalize: without it a session could stage
			// ~10000 chunks × 65 MiB (≈650 GiB) before the final
			// size check ever ran. The declared part size refuses
			// upfront; saveChunk additionally stops writing at the
			// remaining budget.
			existing, totalErr := chunkSessionTotal(dir, index)
			if totalErr != nil {
				respondError(w, r, totalErr)
				return
			}
			if header.Size >= 0 && existing+header.Size > maxChunkedUploadBytes {
				writeAPIError(w, http.StatusRequestEntityTooLarge, "too_large", fmt.Sprintf("Die hochgeladene Datei ist zu groß (max. %d MiB).", maxChunkedUploadBytes>>20), nil)
				return
			}
			if err := saveChunk(dir, index, file, r.FormValue("checksum"), maxChunkedUploadBytes-existing); err != nil {
				if errors.Is(err, errChunkTooLarge) {
					writeAPIError(w, http.StatusRequestEntityTooLarge, "too_large", fmt.Sprintf("Die hochgeladene Datei ist zu groß (max. %d MiB).", maxChunkedUploadBytes>>20), nil)
					return
				}
				if errors.Is(err, errChunkChecksumMismatch) {
					writeAPIError(w, http.StatusBadRequest, "bad_request", err.Error(), nil)
					return
				}
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"received": index})
			return
		}

		// Finalize: assemble the chunks in order and upload as one file.
		filename := filepath.Base(r.FormValue("filename"))
		declaredSize := int64(-1)
		if raw := r.FormValue("size"); raw != "" {
			parsed, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || parsed < 0 {
				writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige Größe.", nil)
				return
			}
			declaredSize = parsed
		}
		assembledPath, size, err := assembleChunks(state.Config.DataDir, dir)
		if err != nil {
			// Gaps/checksum mismatches keep the session so the
			// client can resend the missing/corrupt chunks and
			// finalize again.
			if errors.Is(err, errChunkGap) || errors.Is(err, errChunkChecksumMismatch) {
				writeAPIError(w, http.StatusBadRequest, "bad_request", err.Error(), nil)
				return
			}
			respondError(w, r, err)
			return
		}
		// Size problems keep the session (only the assembled temp
		// file goes away) so the client can correct its declaration
		// and finalize again; the session is discarded together with
		// the assembled file only once the upload itself runs.
		if size == 0 {
			_ = os.Remove(assembledPath)
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Keine Chunks empfangen.", nil)
			return
		}
		if size > maxChunkedUploadBytes {
			_ = os.Remove(assembledPath)
			writeAPIError(w, http.StatusRequestEntityTooLarge, "too_large", fmt.Sprintf("Die hochgeladene Datei ist zu groß (max. %d MiB).", maxChunkedUploadBytes>>20), nil)
			return
		}
		if declaredSize >= 0 && size != declaredSize {
			_ = os.Remove(assembledPath)
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Größe stimmt nicht mit den Chunks überein.", nil)
			return
		}
		defer func() {
			_ = os.Remove(assembledPath)
			_ = os.RemoveAll(dir)
		}()
		assembled, err := os.Open(assembledPath)
		if err != nil {
			respondError(w, r, err)
			return
		}
		defer func() { _ = assembled.Close() }()
		// replace_id turns the finalize into a file replacement of
		// an existing asset (same chunk stream as a fresh upload).
		var asset core.Asset
		if raw := r.FormValue("replace_id"); raw != "" {
			replaceID, parseErr := parseIDString(raw)
			if parseErr != nil {
				writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige replace_id.", nil)
				return
			}
			asset, err = state.Assets.ReplaceFile(r.Context(), access, userID, replaceID, filename, assembled)
		} else {
			asset, err = state.Assets.Upload(r.Context(), access, userID, parentID, filename, assembled)
		}
		if err != nil {
			respondError(w, r, err)
			return
		}
		followVideoThumbnails(r.Context(), state, userID, asset.ID)
		followThumbnails(r.Context(), state, asset.ID)
		followVideoProbe(r.Context(), state, true, asset.ID)
		writeJSON(w, http.StatusCreated, assetMap(asset))
	}
}

// apiAssetChunkDelete discards an unfinished chunk session (the
// studio cancels an upload): the staged chunks are removed so an
// aborted upload leaves no remnants behind. Idempotent — deleting
// an already-gone session succeeds.
func apiAssetChunkDelete(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionAssetsUpload) {
			writeAPIError(w, http.StatusForbidden, "forbidden", "Keine Berechtigung für Uploads.", nil)
			return
		}
		session := r.URL.Query().Get("session")
		if !chunkSessionPattern.MatchString(session) {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige Session-ID.", nil)
			return
		}
		if ownerID, exists := chunkSessionOwnerID(chunkDir(state.Config.DataDir, session)); exists && ownerID != userID && !access.IsAdmin {
			writeAPIError(w, http.StatusForbidden, "forbidden", "Chunk-Session gehört zu einem anderen Benutzer.", nil)
			return
		}
		if err := os.RemoveAll(chunkDir(state.Config.DataDir, session)); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// sweepStaleChunkSessions removes session directories older than 24h
// that were never finalized (client vanished mid-upload). Runs
// opportunistically on every chunk POST; the current session is
// always kept.
func sweepStaleChunkSessions(dataDir, keep string) {
	root := filepath.Join(dataDir, "cache", "chunks")
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-24 * time.Hour)
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == keep {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			_ = os.RemoveAll(filepath.Join(root, entry.Name()))
		}
	}
}

// chunkSessionTotal sums the staged chunk sizes of a session,
// excluding one index (a resent chunk replaces its previous file).
func chunkSessionTotal(dir, excludeIndex string) (int64, error) {
	indices, err := chunkIndices(dir)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, index := range indices {
		if strconv.Itoa(index) == excludeIndex {
			continue
		}
		info, err := os.Stat(filepath.Join(dir, "chunk-"+strconv.Itoa(index)))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return 0, err
		}
		total += info.Size()
	}
	return total, nil
}

// saveChunk streams one chunk to its temp file, hashing it on the
// way, and writes at most limit bytes (the session's remaining
// size budget): exceeding it removes the partial chunk and returns
// errChunkTooLarge. When the client sent the chunk's SHA-256
// (field "checksum"), a mismatch rejects the chunk (it is removed
// so a retry starts clean); the computed checksum is always stored
// as a sidecar for the finalize verification.
func saveChunk(dir, index string, file io.Reader, expectedChecksum string, limit int64) error {
	targetPath := filepath.Join(dir, "chunk-"+index)
	target, err := os.Create(targetPath)
	if err != nil {
		return fmt.Errorf("create chunk: %w", err)
	}
	hasher := sha256.New()
	written, err := io.Copy(io.MultiWriter(target, hasher), io.LimitReader(file, limit+1))
	if err != nil {
		_ = target.Close()
		_ = os.Remove(targetPath)
		return fmt.Errorf("write chunk: %w", err)
	}
	if written > limit {
		_ = target.Close()
		_ = os.Remove(targetPath)
		return errChunkTooLarge
	}
	if err := target.Close(); err != nil {
		_ = os.Remove(targetPath)
		return fmt.Errorf("close chunk: %w", err)
	}
	checksum := hex.EncodeToString(hasher.Sum(nil))
	if expectedChecksum != "" && !strings.EqualFold(expectedChecksum, checksum) {
		_ = os.Remove(targetPath)
		return errChunkChecksumMismatch
	}
	if err := os.WriteFile(targetPath+".sha256", []byte(checksum), 0o644); err != nil {
		return fmt.Errorf("write chunk checksum: %w", err)
	}
	return nil
}

// chunkIndices lists the received chunk indices of a session in
// numeric order (sidecar .sha256 files are not chunks).
func chunkIndices(dir string) ([]int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	indices := []int{}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "chunk-") || strings.HasSuffix(name, ".sha256") {
			continue
		}
		if n, err := strconv.Atoi(strings.TrimPrefix(name, "chunk-")); err == nil {
			indices = append(indices, n)
		}
	}
	sort.Ints(indices)
	return indices, nil
}

// apiAssetChunkStatus reports which chunk indices the server already
// holds for a session, so an interrupted upload can resume instead
// of starting over. A missing session simply reports no chunks.
func apiAssetChunkStatus(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if !access.HasPermission(service.PermissionAssetsUpload) {
			writeAPIError(w, http.StatusForbidden, "forbidden", "Keine Berechtigung für Uploads.", nil)
			return
		}
		session := r.URL.Query().Get("session")
		if !chunkSessionPattern.MatchString(session) {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige Session-ID.", nil)
			return
		}
		if ownerID, exists := chunkSessionOwnerID(chunkDir(state.Config.DataDir, session)); exists && ownerID != userID {
			writeAPIError(w, http.StatusForbidden, "forbidden", "Chunk-Session gehört zu einem anderen Benutzer.", nil)
			return
		}
		received, err := chunkIndices(chunkDir(state.Config.DataDir, session))
		if err != nil {
			received = []int{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"received": received})
	}
}

// assembleChunks concatenates chunk-<index> files into one temp file
// under dataDir/cache and returns its path (the caller removes it).
// The indices must be contiguous from 0 (a gap means the client
// never finished — the session stays for resume), and every chunk
// with a stored sidecar checksum is re-hashed while copying.
func assembleChunks(dataDir, dir string) (string, int64, error) {
	indices, err := chunkIndices(dir)
	if err != nil {
		return "", 0, fmt.Errorf("chunks: %w", err)
	}
	if len(indices) == 0 {
		return "", 0, errChunkGap
	}
	for position, index := range indices {
		if index != position {
			return "", 0, fmt.Errorf("%w: Chunk %d fehlt", errChunkGap, position)
		}
	}
	cacheDir := filepath.Join(dataDir, "cache")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", 0, fmt.Errorf("create assemble dir: %w", err)
	}
	assembled, err := os.CreateTemp(cacheDir, "assemble-*")
	if err != nil {
		return "", 0, fmt.Errorf("assemble: %w", err)
	}
	assembledPath := assembled.Name()
	fail := func(err error) (string, int64, error) {
		_ = assembled.Close()
		_ = os.Remove(assembledPath)
		return "", 0, err
	}
	var size int64
	for _, index := range indices {
		chunkPath := filepath.Join(dir, "chunk-"+strconv.Itoa(index))
		chunk, err := os.Open(chunkPath)
		if err != nil {
			return fail(fmt.Errorf("open chunk: %w", err))
		}
		hasher := sha256.New()
		written, copyErr := io.Copy(io.MultiWriter(assembled, hasher), chunk)
		_ = chunk.Close()
		if copyErr != nil {
			return fail(fmt.Errorf("append chunk: %w", copyErr))
		}
		size += written
		if sidecar, err := os.ReadFile(chunkPath + ".sha256"); err == nil {
			if !strings.EqualFold(strings.TrimSpace(string(sidecar)), hex.EncodeToString(hasher.Sum(nil))) {
				return fail(errChunkChecksumMismatch)
			}
		}
	}
	if err := assembled.Close(); err != nil {
		_ = os.Remove(assembledPath)
		return "", 0, fmt.Errorf("close assembled: %w", err)
	}
	return assembledPath, size, nil
}
