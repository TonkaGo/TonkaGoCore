package pager

import (
	"net/url"
	"strings"
	"testing"
)

func labels(p *Pager) string {
	out := []string{}
	for _, link := range p.Links {
		out = append(out, link.Label)
	}
	return strings.Join(out, " ")
}

func TestLinksWithGaps(t *testing.T) {
	cases := []struct {
		total int64
		page  int
		want  string
	}{
		{0, 1, "1"},
		{35, 1, "1 2 3 4"},
		{200, 1, "1 2 3 … 20"},
		{200, 10, "1 … 8 9 10 11 12 … 20"},
		{200, 20, "1 … 18 19 20"},
		{200, 5, "1 2 3 4 5 6 7 … 20"},
		{200, 99, "1 … 18 19 20"},
	}
	for _, c := range cases {
		if got := labels(New(c.total, 10, c.page, "/news", nil)); got != c.want {
			t.Errorf("total %d page %d: %q, want %q", c.total, c.page, got, c.want)
		}
	}
}

func TestURLsKeepQueryAndDropPageOne(t *testing.T) {
	p := New(100, 10, 3, "/news", url.Values{"q": {"a b"}, "page": {"3"}})
	if got := p.URL(1); got != "/news?q=a+b" {
		t.Errorf("page 1: %q", got)
	}
	if got := p.URL(4); got != "/news?page=4&q=a+b" {
		t.Errorf("page 4: %q", got)
	}
	if p.Prev == nil || p.Prev.Page != 2 || p.Next == nil || p.Next.Page != 4 {
		t.Errorf("prev/next wrong: %+v %+v", p.Prev, p.Next)
	}
	if New(5, 10, 1, "/x", nil).Show() {
		t.Error("single page shown")
	}
	if p.Offset() != 20 {
		t.Errorf("offset %d", p.Offset())
	}
	custom := New(100, 10, 1, "", nil, Param("seite"))
	if custom.URL(2) != "?seite=2" {
		t.Errorf("custom param: %q", custom.URL(2))
	}
}

func TestRenderMarkup(t *testing.T) {
	html := string(New(100, 10, 2, "/n", nil).Render())
	for _, want := range []string{`aria-current="page"`, `rel="prev"`, `rel="next"`, `class="is-gap"`, `href="/n?page=3"`} {
		if !strings.Contains(html, want) {
			t.Errorf("markup misses %q: %s", want, html)
		}
	}
	if New(5, 10, 1, "/n", nil).Render() != "" {
		t.Error("single page renders markup")
	}
	if PageFrom(url.Values{"page": {"x"}}, "page") != 1 || PageFrom(url.Values{"page": {"7"}}, "") != 7 {
		t.Error("PageFrom wrong")
	}
}
