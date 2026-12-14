package render

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestVideoThumbnailHTMLResponsive(t *testing.T) {
	view := NewDocumentView(context.Background(), nil, nil, nil, func(assetID, thumbnail string) string {
		return "/asset/" + assetID
	}, false, nil)
	view.SetVideoThumbnailSources(func(_ context.Context, id int64, config string) ([]VideoSource, string, error) {
		return []VideoSource{
			{Media: "(max-width: 600px)", URL: "/video-thumb/hero/7?variant=0", Type: "video/mp4"},
			{Media: "", URL: "/video-thumb/hero/7", Type: "video/mp4"},
		}, "/video-thumb/hero/7?poster=1", nil
	})
	thumb, err := view.videoThumbnail(7, "hero")
	if err != nil {
		t.Fatalf("videoThumbnail: %v", err)
	}
	html, err := thumb.HTML(Options{"videoAttributes": map[string]any{"controls": "", "class": "hero"}})
	if err != nil {
		t.Fatalf("HTML: %v", err)
	}
	out := string(html)
	for _, want := range []string{
		`<video`, `controls`, `class="hero"`, `poster="/video-thumb/hero/7?poster=1"`,
		`media="(max-width: 600px)"`, `type="video/mp4"`, `src="/video-thumb/hero/7?variant=0"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "<a href") {
		t.Errorf("done renditions must not render the fallback link:\n%s", out)
	}
}

func TestVideoThumbnailFallbackAndErrors(t *testing.T) {
	view := NewDocumentView(context.Background(), nil, nil, nil, func(assetID, thumbnail string) string {
		return "/asset/" + assetID
	}, false, nil)
	thumb, err := view.videoThumbnail("9", "hero")
	if err != nil {
		t.Fatalf("videoThumbnail: %v", err)
	}
	if thumb.URL != "/asset/9" {
		t.Fatalf("fallback URL = %q", thumb.URL)
	}
	html, err := thumb.HTML()
	if err != nil {
		t.Fatalf("HTML: %v", err)
	}
	if !strings.Contains(string(html), `<a href="/asset/9">`) {
		t.Fatalf("fallback link missing: %s", html)
	}
	if _, err := view.videoThumbnail(0, "hero"); err == nil {
		t.Fatal("asset id 0 accepted")
	}
	if _, err := view.videoThumbnail(7, ""); err == nil {
		t.Fatal("empty config name accepted")
	}
	if _, err := thumb.HTML(Options{"bogus": map[string]any{}}); err == nil {
		t.Fatal("unknown option accepted")
	}
}

func TestVideoThumbnailMissingAssetDegradesToEmpty(t *testing.T) {
	view := NewDocumentView(context.Background(), nil, nil, nil, func(assetID, thumbnail string) string {
		return "/asset/" + assetID
	}, false, nil)
	view.SetVideoThumbnailSources(func(_ context.Context, id int64, config string) ([]VideoSource, string, error) {
		return nil, "", fmt.Errorf("video thumbnail config %q not found", config)
	})
	thumb, err := view.videoThumbnail(9, "gone")
	if err != nil {
		t.Fatalf("missing video asset must degrade instead of failing the page: %v", err)
	}
	if thumb.URL != "" || len(thumb.Sources) != 0 || thumb.Poster != "" {
		t.Fatalf("thumb = %+v, want empty", thumb)
	}
}
