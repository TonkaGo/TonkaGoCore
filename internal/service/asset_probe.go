package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/imaging"
)

// ProbeVideoMetadata reads the dimensions and the duration of a video with
// ffprobe and stores them on the asset (width, height and metadata
// "duration_seconds"). It runs after an upload, a replaced file or a restored
// version, and as a backfill. Assets that already carry the values are left
// alone unless force is set.
func (s *AssetService) ProbeVideoMetadata(ctx context.Context, id int64, force bool) error {
	asset, err := s.assets.Get(ctx, id)
	if err != nil {
		return err
	}
	if asset == nil || asset.Type != core.AssetTypeVideo || asset.StorageKey == "" {
		return nil
	}
	var meta map[string]any
	_ = json.Unmarshal(asset.Metadata, &meta)
	if meta == nil {
		meta = map[string]any{}
	}
	_, hasDuration := meta["duration_seconds"]
	if !force && asset.Width != nil && asset.Height != nil && hasDuration {
		return nil
	}

	reader, err := s.binary.Open(ctx, asset.StorageKey)
	if err != nil {
		return fmt.Errorf("open video %d: %w", id, err)
	}
	defer func() { _ = reader.Close() }()
	tmp, err := os.CreateTemp("", "video-probe-*")
	if err != nil {
		return fmt.Errorf("probe temp file: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := io.Copy(tmp, reader); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("copy video %d for probe: %w", id, err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	info, err := imaging.ProbeVideo(ctx, tmp.Name())
	if err != nil {
		return err
	}
	seconds, err := imaging.ProbeDuration(ctx, tmp.Name())
	if err != nil {
		return err
	}
	width, height := int32(info.Width), int32(info.Height)
	if _, err := s.assets.UpdateFile(ctx, id, asset.Checksum, asset.StorageKey, asset.SizeBytes, &width, &height); err != nil {
		return fmt.Errorf("store video dimensions %d: %w", id, err)
	}
	meta["duration_seconds"] = seconds
	encoded, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	if _, err := s.assets.UpdateMetadata(ctx, id, encoded); err != nil {
		return fmt.Errorf("store video duration %d: %w", id, err)
	}
	return nil
}
