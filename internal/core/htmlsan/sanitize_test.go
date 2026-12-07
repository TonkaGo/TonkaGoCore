package htmlsan

import "testing"

func TestSanitizeRemovesScriptsAndHandlers(t *testing.T) {
	input := `<p onclick="evil()">Hallo <b>fett</b></p><script>alert(1)</script><iframe src="https://x"></iframe>`
	out := Sanitize(input)
	if out != `<p>Hallo <b>fett</b></p>` {
		t.Fatalf("sanitize = %q", out)
	}
}

func TestSanitizeStripsUnsafeURLs(t *testing.T) {
	out := Sanitize(`<a href="javascript:alert(1)">x</a><img src="data:text/html;base64,xx">`)
	if out != "<a>x</a><img>" {
		t.Fatalf("sanitize = %q", out)
	}
}

func TestSanitizeKeepsSafeMarkup(t *testing.T) {
	out := Sanitize(`<h2>Titel</h2><ul><li>A</li><li>B</li></ul><a href="https://example.com" title="t">Link</a><img src="/thumb/thumb/1" alt="Bild">`)
	if out != `<h2>Titel</h2><ul><li>A</li><li>B</li></ul><a href="https://example.com" title="t">Link</a><img src="/thumb/thumb/1" alt="Bild">` {
		t.Fatalf("sanitize = %q", out)
	}
}

func TestSanitizeDropsStylesAndClasses(t *testing.T) {
	out := Sanitize(`<p style="color:red" id="x" class="evil">nur Text</p>`)
	if out != "<p>nur Text</p>" {
		t.Fatalf("sanitize = %q", out)
	}
}
