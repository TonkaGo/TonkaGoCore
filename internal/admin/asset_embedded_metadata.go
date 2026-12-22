package admin

// Embedded metadata of an asset file (EXIF, IPTC, XMP, ICC, video
// container tags), read-only for the studio's metadata panel. The
// file streams into exiftool via stdin, so no temp file and no
// storage path is involved; groups that only describe the process
// or the file system (ExifTool, System) are dropped.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// embeddedMetadataTimeout caps one exiftool run (large videos).
const embeddedMetadataTimeout = 20 * time.Second

// embeddedMetadataMaxOutput caps the JSON exiftool may return.
const embeddedMetadataMaxOutput = 4 << 20

type embeddedMetadataEntry struct {
	Group string `json:"group"`
	Tag   string `json:"tag"`
	Value any    `json:"value"`
}

func apiAssetEmbeddedMetadata(state *service.AppState) http.HandlerFunc {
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
				writeAPIError(w, http.StatusNotFound, "not_found", "Nicht gefunden.", nil)
				return
			}
			respondError(w, r, err)
			return
		}
		defer func() { _ = reader.Close() }()
		if asset.Type == "folder" {
			writeJSON(w, http.StatusOK, map[string]any{"available": true, "entries": []embeddedMetadataEntry{}})
			return
		}
		entries, err := readEmbeddedMetadata(r.Context(), reader)
		if err != nil {
			if errors.Is(err, exec.ErrNotFound) {
				writeJSON(w, http.StatusOK, map[string]any{"available": false, "entries": []embeddedMetadataEntry{}})
				return
			}
			writeAPIError(w, http.StatusUnprocessableEntity, "metadata_unreadable", "Die eingebetteten Metadaten konnten nicht gelesen werden.", nil)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"available": true, "entries": entries})
	}
}

// readEmbeddedMetadata runs exiftool on the stream and flattens its
// grouped JSON (-G1) into sorted group/tag/value entries.
func readEmbeddedMetadata(ctx context.Context, content io.Reader) ([]embeddedMetadataEntry, error) {
	exiftool, err := exec.LookPath("exiftool")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, embeddedMetadataTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exiftool, "-j", "-G1", "-a", "-struct", "-fast", "-charset", "utf8", "-")
	cmd.Stdin = content
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &limitedBuffer{buf: &stdout, max: embeddedMetadataMaxOutput}
	cmd.Stderr = &limitedBuffer{buf: &stderr, max: 64 << 10}
	// exiftool may stop reading early (-fast); the resulting broken
	// pipe on stdin is not an error as long as JSON came back.
	runErr := cmd.Run()
	var parsed []map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil || len(parsed) == 0 {
		if runErr != nil {
			return nil, runErr
		}
		return nil, errors.New("exiftool returned no metadata")
	}
	entries := make([]embeddedMetadataEntry, 0, len(parsed[0]))
	for key, value := range parsed[0] {
		group, tag, found := strings.Cut(key, ":")
		if !found {
			continue // SourceFile
		}
		if group == "ExifTool" || group == "System" {
			continue
		}
		if text, ok := value.(string); ok && strings.HasPrefix(text, "(Binary data") {
			continue
		}
		entries = append(entries, embeddedMetadataEntry{Group: group, Tag: tag, Value: value})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Group != entries[j].Group {
			return entries[i].Group < entries[j].Group
		}
		return entries[i].Tag < entries[j].Tag
	})
	return entries, nil
}

// limitedBuffer keeps at most max bytes and silently drops the rest.
type limitedBuffer struct {
	buf *bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if room := l.max - l.buf.Len(); room > 0 {
		if len(p) > room {
			l.buf.Write(p[:room])
		} else {
			l.buf.Write(p)
		}
	}
	return len(p), nil
}
