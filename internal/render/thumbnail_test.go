package render

import (
	"bytes"
	"context"
	"errors"
	"html/template"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/editables"
)

func TestNamespacedTemplateAccess(t *testing.T) {
	view := testView(t, nil, true)
	parsed, err := template.New("ns").Funcs(TemplateFuncs()).Parse(
		`{{ .Doc.Editable.Input "headline" }}|{{ $a := .Doc.Asset }}{{ with $a.Thumbnail 7 "hero" }}{{ .HTML (dict "alt" "x") }}{{ end }}`)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := parsed.Execute(&output, map[string]any{"Doc": view}); err != nil {
		t.Fatalf("template execution: %v", err)
	}
	if !strings.Contains(output.String(), `data-tonkago-editable="headline"`) || !strings.Contains(output.String(), `alt="x"`) {
		t.Fatalf("output = %q", output.String())
	}
}

func TestThumbnailTemplateHTMLAndAttributes(t *testing.T) {
	view := testView(t, nil, false)
	view.SetResponsiveAssetSources(func(_ context.Context, id, name string) (AssetSources, error) {
		if id != "7" || name != "hero" {
			t.Fatalf("unexpected thumbnail: %s %s", id, name)
		}
		return AssetSources{
			SrcSet: "/thumb/hero/7?density=1 1x, /thumb/hero/7?density=2 2x",
			Sources: []editables.AssetSource{{
				Media: "(max-width: 600px)", URL: "/thumb/hero/7?variant=0",
				SrcSet: "/thumb/hero/7?variant=0&density=1 1x, /thumb/hero/7?variant=0&density=2 2x",
			}},
		}, nil
	})
	thumbnail, err := view.thumbnail(7, "hero")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := template.New("example").Funcs(TemplateFuncs()).Parse(`{{$thumb := .Doc.Asset.Thumbnail .Image "hero"}}{{ $thumb.HTML (dict "alt" "Titel") }}`)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := parsed.Execute(&output, map[string]any{"Doc": view, "Image": 7}); err != nil {
		t.Fatalf("template execution: %v", err)
	}
	if !strings.Contains(output.String(), `alt="Titel"`) {
		t.Fatalf("template output = %q", output.String())
	}
	mediaURL, err := thumbnail.Media("(max-width: 600px)")
	if err != nil || mediaURL != "/thumb/hero/7?variant=0" {
		t.Fatalf("media URL = %q, %v", mediaURL, err)
	}
	html, err := thumbnail.HTML(Options{
		"pictureAttributes": map[string]any{"class": "hero"},
		"imgAttributes":     map[string]any{"alt": `"quoted"`, "loading": "lazy"},
		"sourceCallback": func(attrs map[string]string) map[string]string {
			attrs["data-kind"] = "small"
			return attrs
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		`<picture class="hero">`, `data-kind="small"`, `alt="&#34;quoted&#34;"`,
		`loading="lazy"`, `density=2 2x`, `src="/thumb/hero/7"`,
	} {
		if !strings.Contains(string(html), expected) {
			t.Fatalf("missing %q in %q", expected, html)
		}
	}
	if _, err := thumbnail.HTML(Options{"imgAttributes": map[string]any{"onerror": "alert(1)"}}); err == nil {
		t.Fatal("event-handler attribute must be rejected")
	}
	if _, err := thumbnail.HTML(Options{"imgAttributes": map[string]any{"style": "background:url(javascript:alert(1))"}}); err == nil {
		t.Fatal("unsafe inline style must be rejected")
	}
	if _, err := thumbnail.HTML(Options{"imgCallback": func(attrs map[string]string) map[string]string {
		attrs["src"] = "javascript:alert(1)"
		return attrs
	}}); err == nil {
		t.Fatal("callback must not bypass attribute validation")
	}
}

func TestThumbnailErrorsAndDataAttributes(t *testing.T) {
	view := testView(t, nil, false)
	if _, err := view.thumbnail(-1, "hero"); err == nil {
		t.Fatal("invalid asset ID accepted")
	}

	if _, err := view.thumbnail(2.5, "hero"); err == nil {
		t.Fatal("fractional asset ID accepted")
	}
	large, err := view.thumbnail(float64(1_000_000), "hero")
	if err != nil || large.URL != "/thumb/hero/1000000" {
		t.Fatalf("numeric ID = %+v, %v", large, err)
	}
	if _, err := view.thumbnail(7, ""); err == nil {
		t.Fatal("empty config accepted")
	}
	lookupErr := errors.New("unavailable")
	view.SetResponsiveAssetSources(func(context.Context, string, string) (AssetSources, error) {
		return AssetSources{}, lookupErr
	})
	if _, err := view.thumbnail(7, "hero"); !errors.Is(err, lookupErr) {
		t.Fatalf("lookup error = %v", err)
	}
	thumbnail := Thumbnail{URL: "/thumb/hero/7", SrcSet: "/thumb/hero/7?density=2 2x"}
	html, err := thumbnail.HTML(Options{"useDataSrc": true, "disableImgTag": false})
	if err != nil || !strings.Contains(string(html), `data-src="/thumb/hero/7"`) || !strings.Contains(string(html), `data-srcset=`) {
		t.Fatalf("data-src output = %q, %v", html, err)
	}
	if _, err := thumbnail.Media("missing"); err == nil {
		t.Fatal("unknown media query accepted")
	}
}

func TestThumbnailCallbacksRunOnceAfterAllOptions(t *testing.T) {
	calls := 0
	html, err := (Thumbnail{URL: "/image"}).HTML(
		Options{"imgCallback": func(attrs map[string]string) map[string]string {
			calls++
			attrs["title"] = attrs["alt"]
			return attrs
		}},
		Options{"alt": "final"},
	)
	if err != nil || calls != 1 || !strings.Contains(string(html), `title="final"`) {
		t.Fatalf("callback calls = %d, output = %q, err = %v", calls, html, err)
	}
}
