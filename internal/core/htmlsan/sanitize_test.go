package htmlsan

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSanitizeBoundsFormattingReconstruction(t *testing.T) {
	var input strings.Builder
	input.WriteString("<p>")
	for i := range 300 {
		input.WriteString(`<b id=` + strconv.Itoa(i) + `>`)
	}
	input.WriteString("<script>secret()</script>")
	input.WriteString(strings.Repeat("<p>x", 100_000))
	started := time.Now()
	out := Sanitize(input.String())
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("sanitize took %s", elapsed)
	}
	if strings.Contains(out, "<") || strings.Contains(out, "secret") || !strings.HasPrefix(out, "xxx") {
		t.Fatalf("expected escaped text only, got %q…", out[:min(len(out), 80)])
	}
	// Ordinary rich text is not affected by the bound.
	normal := strings.Repeat("<p>Hallo <b>fett</b> und <i>kursiv</i></p>", 5_000)
	if Sanitize(normal) != normal {
		t.Fatal("ordinary rich text must pass unchanged")
	}
}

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

func TestSanitizeKeepsInternalDocumentReference(t *testing.T) {
	input := `<a href="/_tonkago/document/7?x=1&amp;y=2">Seite</a>`
	if got := Sanitize(input); got != input {
		t.Fatalf("reference = %q", got)
	}
}

func TestSanitizeDropsStylesAndClasses(t *testing.T) {
	out := Sanitize(`<p style="color:red" id="x" class="evil">nur Text</p>`)
	if out != "<p>nur Text</p>" {
		t.Fatalf("sanitize = %q", out)
	}
}

func TestSanitizeKeepsSafeAlignmentAndProjectStyles(t *testing.T) {
	out := Sanitize(`<p style="text-align: center; color:red" class="tonkago-rte-lead evil">Text</p><h2 style="text-align:justify;background:url(javascript:evil)">Titel</h2>`)
	want := `<p style="text-align: center" class="tonkago-rte-lead">Text</p><h2 style="text-align: justify">Titel</h2>`
	if out != want {
		t.Fatalf("sanitize = %q, want %q", out, want)
	}
}
