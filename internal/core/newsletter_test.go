package core

import (
	"strings"
	"testing"
)

func TestHasNewsletterUnsubscribeLink(t *testing.T) {
	placeholder := strings.Repeat("x", 43)
	link := "https://example.test/_tonkago/newsletter/unsubscribe?token=" + placeholder
	for _, tt := range []struct {
		name string
		body string
		want bool
	}{
		{"link", `<a href="` + link + `">Unsubscribe</a>`, true},
		{"html-escaped query", `<a href="` + link + `&amp;source=mail">Unsubscribe</a>`, true},
		{"text only", `<p>` + link + `</p>`, false},
		{"wrong path", `<a href="https://example.test/other?token=` + placeholder + `">Unsubscribe</a>`, false},
		{"relative link", `<a href="/_tonkago/newsletter/unsubscribe?token=` + placeholder + `">Unsubscribe</a>`, false},
		{"duplicate token", `<a href="` + link + `&amp;token=other">Unsubscribe</a>`, false},
		{"duplicate href", `<a href="https://example.test" href="` + link + `">Unsubscribe</a>`, false},
		{"encoded placeholder", `<a href="https://example.test/_tonkago/newsletter/unsubscribe?token=&#120;` + placeholder[1:] + `" title="token=` + placeholder + `">Unsubscribe</a>`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := HasNewsletterUnsubscribeLink(tt.body, placeholder); got != tt.want {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}
