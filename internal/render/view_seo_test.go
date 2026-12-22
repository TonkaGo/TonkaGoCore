package render

import (
	"context"
	"html/template"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestSeoHeadRendersTagsAndContributions(t *testing.T) {
	view := NewDocumentView(context.Background(), nil, nil, nil, nil, false, nil)
	if got := view.SeoHead(); got != "" {
		t.Fatalf("without data = %q", got)
	}
	view.SetSeo(SeoInfo{
		Title: `A "quoted" <title>`, Description: "Short & sweet", URL: "https://example.test/page",
		Robots: "noindex,follow", ImageURL: "https://example.test/asset/7", SiteName: "Site", Language: "de",
		Page: core.HeadPage{DocumentID: 4, Path: "/page"},
	})
	view.SetHeadContributors([]core.HeadContributor{
		func(_ context.Context, page core.HeadPage) template.HTML {
			return template.HTML(`<script data-doc="` + strings.TrimPrefix(page.Path, "/") + `"></script>`)
		},
		func(context.Context, core.HeadPage) template.HTML { return "" },
	})
	html := string(view.SeoHead())
	for _, want := range []string{
		`<meta name="description" content="Short &amp; sweet">`,
		`<link rel="canonical" href="https://example.test/page">`,
		`<meta name="robots" content="noindex,follow">`,
		`<meta property="og:title" content="A &#34;quoted&#34; &lt;title&gt;">`,
		`<meta property="og:image" content="https://example.test/asset/7">`,
		`<meta name="twitter:card" content="summary_large_image">`,
		`<script data-doc="page"></script>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in:\n%s", want, html)
		}
	}
	// An explicit canonical wins over the page URL.
	view.SetSeo(SeoInfo{URL: "https://example.test/page", Canonical: "https://example.test/main"})
	if got := string(view.SeoHead()); !strings.Contains(got, `href="https://example.test/main"`) || strings.Contains(got, `href="https://example.test/page"`) {
		t.Fatalf("canonical = %s", got)
	}
}

func TestSeoHeadSkipsContributionsInEditMode(t *testing.T) {
	view := NewDocumentView(context.Background(), nil, nil, nil, nil, true, nil)
	view.SetSeo(SeoInfo{Description: "d", URL: "https://example.test/"})
	view.SetHeadContributors([]core.HeadContributor{
		func(context.Context, core.HeadPage) template.HTML { return "<script>tracking</script>" },
	})
	if got := string(view.SeoHead()); strings.Contains(got, "tracking") || !strings.Contains(got, `name="description"`) {
		t.Fatalf("edit mode head = %s", got)
	}
}
