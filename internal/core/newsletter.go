package core

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// HasNewsletterUnsubscribeLink checks the rendered HTML, not just its text.
// The caller must additionally ensure the link belongs to the intended site.
func HasNewsletterUnsubscribeLink(body, placeholder string) bool {
	if len(placeholder) != 43 {
		return false
	}
	replacement := strings.Repeat("Q", 43)
	if placeholder == replacement {
		replacement = strings.Repeat("R", 43)
	}
	tokenizer := html.NewTokenizer(strings.NewReader(body))
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return false
		case html.StartTagToken, html.SelfClosingTagToken:
			raw := string(tokenizer.Raw())
			token := tokenizer.Token()
			if !newsletterUnsubscribeAnchor(token, placeholder) {
				continue
			}
			changed := html.NewTokenizer(strings.NewReader(strings.ReplaceAll(raw, placeholder, replacement)))
			changed.Next()
			if newsletterUnsubscribeAnchor(changed.Token(), replacement) {
				return true
			}
		}
	}
}

func newsletterUnsubscribeAnchor(token html.Token, placeholder string) bool {
	if token.Data != "a" {
		return false
	}
	var href string
	hrefs := 0
	for _, attr := range token.Attr {
		if attr.Key == "href" {
			href = attr.Val
			hrefs++
		}
	}
	if hrefs != 1 {
		return false
	}
	target, err := url.Parse(href)
	if err != nil || (target.Scheme != "https" && target.Scheme != "http") ||
		target.Hostname() == "" || target.User != nil || target.Path != "/_tonkago/newsletter/unsubscribe" {
		return false
	}
	query, err := url.ParseQuery(target.RawQuery)
	return err == nil && len(query["token"]) == 1 && query["token"][0] == placeholder
}
