package imaging

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
)

// The stored file holds no active content and stays readable.
func FuzzSanitizeSVG(f *testing.F) {
	for _, seed := range []string{
		`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="5"><path d="M0 0"/></svg>`,
		`<svg viewBox="0 0 NaN Inf"><script>x</script><use href="#a"/><use xlink:href="http://x/"/></svg>`,
		`<svg onload="x()"><g fill="url(#a)"/><g fill="url(http://x/)"/><text>&lt;script&gt;</text></svg>`,
		`<x:svg xmlns:x="a" x:xmlns="b"><x:a x:onclick="1"/></x:svg>`,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		clean, width, height, err := SanitizeSVG(raw)
		if err != nil {
			return
		}
		if width < 1 || height < 1 {
			t.Fatalf("size %dx%d", width, height)
		}
		decoder := xml.NewDecoder(bytes.NewReader(clean))
		for {
			token, err := decoder.Token()
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				t.Fatalf("%q became unreadable %q: %v", raw, clean, err)
			}
			element, ok := token.(xml.StartElement)
			if !ok {
				continue
			}
			if !safeSVGElements[strings.ToLower(element.Name.Local)] {
				t.Fatalf("%q kept <%s>", raw, element.Name.Local)
			}
			for _, attribute := range element.Attr {
				name := strings.ToLower(attribute.Name.Local)
				if strings.HasPrefix(name, "on") || name == "style" || name == "src" ||
					name == "href" && !strings.HasPrefix(strings.TrimSpace(attribute.Value), "#") {
					t.Fatalf("%q kept %s=%q", raw, name, attribute.Value)
				}
			}
		}
	})
}
