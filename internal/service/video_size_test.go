package service

import "testing"

func TestVideoTargetSize(t *testing.T) {
	cases := []struct {
		name             string
		srcW, srcH       int
		wantW, wantH     int
		highRes          float64
		expectW, expectH int
	}{
		{"landscape width only", 3840, 2160, 1280, 0, 1, 1280, 720},
		{"portrait width only, no upscale", 720, 1280, 1280, 0, 1, 720, 1280},
		{"portrait height only", 2160, 3840, 0, 1280, 1, 720, 1280},
		{"both zero keeps source", 1920, 1080, 0, 0, 1, 1920, 1080},
		{"retina doubles the source", 1920, 1080, 0, 0, 2, 3840, 2160},
		{"full box is used as configured", 800, 600, 1280, 720, 1, 1280, 720},
		{"retina applies to a derived width", 3840, 2160, 1280, 0, 2, 2560, 1440},
	}
	for _, c := range cases {
		w, h := videoTargetSize(c.srcW, c.srcH, c.wantW, c.wantH, c.highRes)
		if w != c.expectW || h != c.expectH {
			t.Errorf("%s: got %dx%d, want %dx%d", c.name, w, h, c.expectW, c.expectH)
		}
	}
}
