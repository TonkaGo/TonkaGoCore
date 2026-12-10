package admin

// Chunked upload (editor-style) for large files: the studio uploads
// chunks in order (POST with session id, index, file field) and
// finalizes with ?complete=1 — the assembled file runs through the
// normal upload path (content-based type detection, limits).

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/tonkago/tonkago/internal/service"
)

// chunkSessionPattern guards the temp dir name.
var chunkSessionPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,64}$`)

// chunkIndexPattern guards the chunk index.
var chunkIndexPattern = regexp.MustCompile(`^[0-9]{1,6}$`)

// chunkDir is the temp directory for chunk sessions under the data dir.
func chunkDir(dataDir, session string) string {
	return filepath.Join(dataDir, "cache", "chunks", session)
}

// apiAssetChunkUpload receives one chunk of a chunked upload.
func apiAssetChunkUpload(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		session := r.URL.Query().Get("session")
		if !chunkSessionPattern.MatchString(session) {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Ungültige Session-ID.", nil)
			return
		}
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
		complete := r.URL.Query().Get("complete") == "1"

		if !complete {
			r.Body = http.MaxBytesReader(w, r.Body, 65<<20)
			if err := r.ParseMultipartForm(8 << 20); err != nil {
				writeAPIError(w, http.StatusBadRequest, "bad_request", "Upload zu groß oder ungültig.", nil)
				return
			}
			file, _, err := r.FormFile("file")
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
			if err := saveChunk(dir, index, file); err != nil {
				respondError(w, r, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"received": index})
			return
		}

		// Finalize: assemble the chunks in order and upload as one file.
		filename := filepath.Base(r.FormValue("filename"))
		assembled, size, err := assembleChunks(dir)
		if err != nil {
			respondError(w, r, err)
			return
		}
		defer func() {
			_ = assembled.Close()
			_ = os.RemoveAll(dir)
		}()
		if size == 0 {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Keine Chunks empfangen.", nil)
			return
		}
		if size > 256<<20 {
			writeAPIError(w, http.StatusRequestEntityTooLarge, "too_large", "Die hochgeladene Datei ist zu groß (max. 256 MiB).", nil)
			return
		}
		asset, err := state.Assets.Upload(r.Context(), access, userID, parentID, filename, assembled)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, assetMap(asset))
	}
}

// saveChunk streams one chunk to its temp file.
func saveChunk(dir, index string, file io.Reader) error {
	target, err := os.Create(filepath.Join(dir, "chunk-"+index))
	if err != nil {
		return fmt.Errorf("create chunk: %w", err)
	}
	defer func() { _ = target.Close() }()
	if _, err := io.Copy(target, file); err != nil {
		return fmt.Errorf("write chunk: %w", err)
	}
	return nil
}

// assembleChunks concatenates chunk-<index> files into one temp file.
func assembleChunks(dir string) (*os.File, int64, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, 0, fmt.Errorf("chunks: %w", err)
	}
	assembled, err := os.CreateTemp("", "assemble-*")
	if err != nil {
		return nil, 0, fmt.Errorf("assemble: %w", err)
	}
	// Numeric order: os.ReadDir sorts lexicographically, so chunk-10
	// would come before chunk-2 and corrupt the assembled file.
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "chunk-") {
			names = append(names, strings.TrimPrefix(entry.Name(), "chunk-"))
		}
	}
	sort.Slice(names, func(i, j int) bool {
		left, leftErr := strconv.Atoi(names[i])
		right, rightErr := strconv.Atoi(names[j])
		if leftErr != nil || rightErr != nil {
			return names[i] < names[j]
		}
		return left < right
	})
	var size int64
	for _, index := range names {
		chunk, err := os.Open(filepath.Join(dir, "chunk-"+index))
		if err != nil {
			_ = assembled.Close()
			return nil, 0, fmt.Errorf("open chunk: %w", err)
		}
		written, err := io.Copy(assembled, chunk)
		_ = chunk.Close()
		if err != nil {
			_ = assembled.Close()
			return nil, 0, fmt.Errorf("append chunk: %w", err)
		}
		size += written
	}
	_, _ = assembled.Seek(0, 0)
	return assembled, size, nil
}
