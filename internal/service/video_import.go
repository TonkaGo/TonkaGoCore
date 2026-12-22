package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// MaxImportVideoBytes caps a video a bundle imports.
const MaxImportVideoBytes = 100 << 20

var errImportVideoSize = fmt.Errorf("%w: das Video ist größer als %d MB", core.ErrInvalid, MaxImportVideoBytes>>20)

// VideoImport mirrors bundle.VideoImport.
type VideoImport struct {
	Folder    string
	Filename  string
	Content   io.Reader
	Language  string
	Title     string
	Copyright string
	SourceURL string
}

// ImportVideo creates a video asset from content a bundle fetched outside.
// The content is streamed to the storage; its first bytes decide about the
// type, not the filename.
func (s *AssetService) ImportVideo(ctx context.Context, access core.UserAccess, userID int64, video VideoImport) (core.Asset, error) {
	if !access.HasPermission(PermissionAssetsUpload) {
		return core.Asset{}, core.ErrForbidden
	}
	if video.Content == nil {
		return core.Asset{}, fmt.Errorf("%w: Video fehlt", core.ErrInvalid)
	}
	head := make([]byte, 512)
	n, err := io.ReadFull(video.Content, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return core.Asset{}, fmt.Errorf("read video: %w", err)
	}
	head = head[:n]
	extension := map[string]string{"video/mp4": "mp4", "video/webm": "webm"}[http.DetectContentType(head)]
	if extension == "" {
		return core.Asset{}, fmt.Errorf("%w: kein unterstütztes Videoformat (MP4 oder WebM)", core.ErrInvalid)
	}
	base := strings.TrimSpace(video.Filename)
	if ext := filenameExtension(base); ext != "" {
		base = strings.TrimSuffix(base, "."+ext)
	}
	target, err := s.importTarget(ctx, access, userID, video.Folder, base+"."+extension, video.SourceURL, core.AssetTypeVideo)
	if err != nil {
		return core.Asset{}, err
	}
	if target.existing != nil {
		return *target.existing, nil
	}
	metadata, err := json.Marshal(importMetadata(video.Language, "", video.Title, video.Copyright, video.SourceURL))
	if err != nil {
		return core.Asset{}, err
	}
	content := &cappedReader{reader: io.MultiReader(bytes.NewReader(head), video.Content), left: MaxImportVideoBytes}
	return s.storeUploadWith(ctx, &target.folderID, target.path, target.filename, content, metadata, &userID, userID)
}

// cappedReader fails when the content is too large, so that a cut file is
// never stored.
type cappedReader struct {
	reader io.Reader
	left   int64
}

func (r *cappedReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if r.left -= int64(n); r.left < 0 {
		return 0, errImportVideoSize
	}
	return n, err
}
