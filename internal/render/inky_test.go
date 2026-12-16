package render

import (
	"strings"
	"testing"
)

func TestConvertInkyRowColumnsSpacerButton(t *testing.T) {
	in := `<container><row><columns large="6" small="12"><p>Half</p></columns><columns large="6"><p>Half2</p></columns></row><spacer size="24"></spacer><button href="https://example.com">Go</button></container>`
	out := ConvertInky(in)
	for _, want := range []string{`width="100%"`, `height="24"`, `href="https://example.com"`, "Half", "Half2", "Go"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if got := strings.Count(out, `width="50%"`); got != 2 {
		t.Fatalf("half columns = %d, want 2:\n%s", got, out)
	}
	for _, leftover := range []string{"<row", "<container", "<columns", "<spacer", "<button"} {
		if strings.Contains(out, leftover) {
			t.Fatalf("inky tag %q remains:\n%s", leftover, out)
		}
	}
}

func TestMaybeConvertInkyPassthrough(t *testing.T) {
	plain := `<html><body><p>Hello</p></body></html>`
	if got := MaybeConvertInky(plain); got != plain {
		t.Fatalf("plain html changed: %q", got)
	}
	if HasInkyTags(plain) {
		t.Fatal("false positive on plain html")
	}
	if !HasInkyTags(`<row><columns/></row>`) {
		t.Fatal("missed inky tags")
	}
	if got := ConvertInky(`<p class="x">Text</p>`); got != `<p class="x">Text</p>` {
		t.Fatalf("passthrough changed: %q", got)
	}
}
