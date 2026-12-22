package service

import (
	"errors"
	"math"
	"net/url"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/imaging"
)

func TestThumbnailRegionQueryIsSignedPerAssetAndConfig(t *testing.T) {
	secret := "s3cret-s3cret-s3cret"
	region := &imaging.Region{X: 10.123, Y: 20, W: 50, H: 40}
	query := ThumbnailRegionQuery(secret, 7, "teaser", region)
	values, err := url.ParseQuery(query)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseThumbnailRegion(secret, 7, "teaser", values)
	if err != nil || parsed == nil {
		t.Fatalf("parse signed region: %v", err)
	}
	if parsed.X != 10.12 || parsed.W != 50 {
		t.Fatalf("parsed region = %+v", *parsed)
	}
	for _, tc := range []struct {
		name   string
		id     int64
		config string
		mutate func(url.Values)
	}{
		{"other asset", 8, "teaser", nil},
		{"other config", 7, "thumb", nil},
		{"tampered", 7, "teaser", func(v url.Values) { v.Set("region", "0,0,100,100") }},
		{"unsigned", 7, "teaser", func(v url.Values) { v.Del("rs") }},
	} {
		copied := url.Values{}
		for key, value := range values {
			copied[key] = append([]string(nil), value...)
		}
		if tc.mutate != nil {
			tc.mutate(copied)
		}
		if _, err := ParseThumbnailRegion(secret, tc.id, tc.config, copied); !errors.Is(err, core.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", tc.name, err)
		}
	}
	if region, err := ParseThumbnailRegion(secret, 7, "teaser", url.Values{}); err != nil || region != nil {
		t.Fatalf("no region: %v %v", region, err)
	}
}

func TestThumbnailFrameFollowsFocusCropAndRegion(t *testing.T) {
	width, height := int32(1200), int32(800)
	asset := core.Asset{Width: &width, Height: &height, Metadata: []byte(`{"focus_x":50,"focus_y":50}`)}
	teaser := &core.ThumbnailConfig{Name: "teaser", Width: 800, Height: 600, Mode: core.ThumbnailModeFocus}
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.01 }

	frame := ThumbnailFrame(teaser, asset, nil)
	if !near(frame.X, 5.58) || !near(frame.W, 88.83) || frame.Y != 0 || frame.H != 100 {
		t.Fatalf("focus frame = %+v", frame)
	}
	if frame := ThumbnailFrame(nil, asset, nil); frame.W != 100 || frame.H != 100 {
		t.Fatalf("original frame = %+v", frame)
	}
	fit := &core.ThumbnailConfig{Name: "fit", Width: 800, Height: 600, Mode: core.ThumbnailModeFit}
	region := &imaging.Region{X: 10, Y: 10, W: 40, H: 50}
	if frame := ThumbnailFrame(fit, asset, region); frame != *region {
		t.Fatalf("fit frame = %+v, want the region", frame)
	}
	// 480x400 px region into 4:3: full width, 360 px high around the focus.
	frame = ThumbnailFrame(teaser, asset, region)
	if frame.X != 10 || frame.W != 40 || !near(frame.H, 45) {
		t.Fatalf("region focus frame = %+v", frame)
	}
}
