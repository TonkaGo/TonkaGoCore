package store_test

import (
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// TestVideoThumbnailConfigRoundTrip exercises the sqlc-backed config
// CRUD and rendition upsert/list/status cycle against PostgreSQL.
func TestVideoThumbnailConfigRoundTrip(t *testing.T) {
	db := dbtest.New(t)
	ctx := db.Ctx
	configs := store.NewVideoThumbnailConfigs(db.Queries())

	frameTime := 2.5
	created, err := configs.Insert(ctx, core.VideoThumbnailConfig{
		Name: "hero-video", GroupName: "media", Description: "Hero",
		Width: 1280, Height: 720, Mode: core.VideoThumbnailModeFit,
		Format: core.VideoFormatAuto, Quality: 82, HighResolution: 1,
		FrameTime: 1, PosterFormat: core.ThumbnailFormatJpeg,
		Responsive: true,
		ResponsiveVariants: []core.VideoResponsiveVariant{
			{Media: "(max-width: 600px)", Width: 480, Height: 270, FrameTime: &frameTime},
		},
	})
	if err != nil {
		t.Fatalf("insert config: %v", err)
	}
	if created.ID < 1 || created.ResponsiveVariants == nil || len(created.ResponsiveVariants) != 1 {
		t.Fatalf("created config malformed: %+v", created)
	}

	byName, err := configs.GetByName(ctx, "hero-video")
	if err != nil || byName == nil || byName.Name != "hero-video" {
		t.Fatalf("get by name: %v %+v", err, byName)
	}

	updated, err := configs.Update(ctx, core.VideoThumbnailConfig{ID: created.ID, Width: 960, Height: 540})
	if err != nil {
		t.Fatalf("update config: %v", err)
	}
	if updated.Width != 960 || updated.Height != 540 {
		t.Fatalf("update not applied: %+v", updated)
	}
	// Partial update must keep name/variants.
	if updated.Name != "hero-video" || len(updated.ResponsiveVariants) != 1 {
		t.Fatalf("partial update clobbered fields: %+v", updated)
	}

	// Rendition cycle: need an asset row (FK).
	var assetID int64
	err = db.Pool.QueryRow(ctx, `INSERT INTO assets (filename, path, type, mime_type, storage_key, checksum)
		VALUES ('clip.mp4', '/hero/clip.mp4', 'video', 'video/mp4', 'src/clip.mp4', 'sum1') RETURNING id`).Scan(&assetID)
	if err != nil {
		t.Fatalf("insert asset: %v", err)
	}
	defer func() {
		_, _ = db.Pool.Exec(ctx, `DELETE FROM assets WHERE id = $1`, assetID)
	}()

	rendition, err := configs.UpsertRendition(ctx, core.VideoRendition{
		AssetID: assetID, ConfigName: "hero-video", Variant: -1,
		Format: core.VideoFormatMP4, Width: 960, Height: 540, Status: core.VideoRenditionQueued,
	})
	if err != nil {
		t.Fatalf("upsert rendition: %v", err)
	}
	if rendition.ID < 1 || rendition.Status != core.VideoRenditionQueued {
		t.Fatalf("rendition malformed: %+v", rendition)
	}

	if err := configs.UpdateRenditionStatus(ctx, assetID, "hero-video", -1,
		core.VideoRenditionDone, "", "video-thumbs/x.mp4", "video-thumbs/x.jpg", "chk", 1234, 960, 540); err != nil {
		t.Fatalf("update rendition status: %v", err)
	}
	got, err := configs.GetRendition(ctx, assetID, "hero-video", -1)
	if err != nil || got == nil || got.Status != core.VideoRenditionDone || got.StorageKey != "video-thumbs/x.mp4" || got.SizeBytes != 1234 {
		t.Fatalf("get rendition: %v %+v", err, got)
	}

	list, err := configs.List(ctx)
	if err != nil {
		t.Fatalf("list configs: %v", err)
	}
	found := false
	for _, config := range list {
		if config.Name == "hero-video" {
			found = true
		}
	}
	if !found {
		t.Fatal("list does not contain hero-video")
	}

	if err := configs.DeleteRenditionsForAsset(ctx, assetID); err != nil {
		t.Fatalf("delete renditions for asset: %v", err)
	}
	if err := configs.Delete(ctx, created.ID); err != nil {
		t.Fatalf("delete config: %v", err)
	}
	if _, err := configs.GetByID(ctx, created.ID); err != nil {
		t.Fatalf("get deleted config: %v", err)
	}
}
