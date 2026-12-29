package service

import (
	"context"
	"fmt"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/imaging"
	"image"
)

func watermarkID(steps []core.ThumbnailTransform) int64 {
	if n := len(steps); n != 0 && steps[n-1].Type == "watermark" {
		return steps[n-1].AssetID
	}
	return 0
}

func validLogo(asset *core.Asset) bool {
	return asset != nil && asset.Type == core.AssetTypeImage && asset.SizeBytes > 0 && asset.SizeBytes <= 8<<20 &&
		(asset.MimeType == "image/png" || asset.MimeType == "image/jpeg" || asset.MimeType == "image/webp")
}

func (s *AssetService) loadLogo(ctx context.Context, asset *core.Asset) (image.Image, error) {
	r, err := s.binary.Open(ctx, asset.StorageKey)
	if err != nil {
		return nil, fmt.Errorf("open watermark: %w", err)
	}
	defer func() { _ = r.Close() }()
	data, err := readImageSource(r, asset.SizeBytes)
	if err != nil {
		return nil, fmt.Errorf("read watermark: %w", err)
	}
	return imaging.DecodeWatermark(data)
}

func (s *ThumbnailConfigService) validateWatermarkAssets(ctx context.Context, access core.UserAccess, cfg core.ThumbnailConfig) error {
	checked := map[int64]bool{}
	check := func(steps []core.ThumbnailTransform, field string) error {
		id := watermarkID(steps)
		if id == 0 || checked[id] {
			return nil
		}
		if s.assets == nil {
			return core.ErrForbidden
		}
		asset, err := s.assets.Get(ctx, access, id)
		if err != nil {
			return err
		}
		if validLogo(asset) {
			if _, err = s.assets.loadLogo(ctx, asset); err == nil {
				checked[id] = true
				return nil
			}
		}
		return &ValidationError{Message: "Invalid thumbnail configuration.", Fields: map[string][]string{field: {"invalid"}}}
	}
	if err := check(cfg.Transformations, "transformations"); err != nil {
		return err
	}
	for _, variant := range cfg.Responsive {
		if opt := variant.Options; opt != nil && opt.Transformations != nil {
			if err := check(*opt.Transformations, "responsive"); err != nil {
				return err
			}
		}
	}
	return nil
}
