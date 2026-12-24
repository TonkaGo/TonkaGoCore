package htmlsan

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// A browser must find nothing in the result that the allowlist refuses.
func FuzzSanitize(f *testing.F) {
	for _, seed := range []string{
		`<p class="text-left" onclick="x()">a</p>`, `<a href="java&#9;script:alert(1)">x</a>`,
		`<svg><style><img src=x onerror=alert(1)></style></svg>`, `<math><mtext><table><mglyph><style><img src=x onerror=1>`,
		`<noscript><p title="</noscript><img src=x onerror=1>">`, `<template><script>x</script></template>`,
		`<textarea></textarea><img src="data:text/html,x">`, `<table><a href=1><td></a>`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		clean := Sanitize(raw)
		nodes, err := html.ParseFragment(strings.NewReader(clean), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
		if err != nil {
			t.Fatal(err)
		}
		var walk func(node *html.Node)
		walk = func(node *html.Node) {
			if node.Type == html.ElementNode {
				attributes, ok := allowedTags[node.Data]
				if !ok {
					t.Fatalf("%q kept <%s>: %q", raw, node.Data, clean)
				}
				for _, attribute := range node.Attr {
					if !attributes[attribute.Key] || (attribute.Key == "href" || attribute.Key == "src") && !allowedURL(attribute.Val) {
						t.Fatalf("%q kept %s=%q: %q", raw, attribute.Key, attribute.Val, clean)
					}
				}
			}
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				walk(child)
			}
		}
		for _, node := range nodes {
			walk(node)
		}
	})
}
