package form

import (
	"strings"
	"testing"
)

func TestWidthPlacesFieldsInAGrid(t *testing.T) {
	plain := string(New("plain").Text("name").Render(RenderState{}))
	if strings.Contains(plain, "--grid") || strings.Contains(plain, "form-col-") {
		t.Fatalf("a form without widths must keep its markup: %s", plain)
	}
	d := New("address").Text("zip", Width(4)).Text("city", Width(8), Class("wide")).Text("street", Width(12)).StackBelow(StackSmall)
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	html := string(d.Render(RenderState{}))
	for _, want := range []string{
		`class="tonkago-form tonkago-form--grid tonkago-form--from-small"`,
		`tonkago-form-field--text tonkago-form-col-4"`, `tonkago-form-col-8 wide"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in %s", want, html)
		}
	}
	if strings.Contains(html, "form-col-12") {
		t.Error("a full row needs no class")
	}
	if medium := string(New("m").Text("a", Width(6)).Render(RenderState{})); !strings.Contains(medium, "--from-medium") {
		t.Error("medium is the default size")
	}
	if parts := d.RenderParts("zip", RenderState{}); !strings.Contains(parts.Class, "form-col-4") {
		t.Errorf("own templates need the class too: %q", parts.Class)
	}
}

func TestCheckRefusesWrongLayout(t *testing.T) {
	for name, d := range map[string]*Definition{
		"wide":     New("a").Text("x", Width(13)),
		"negative": New("b").Text("x", Width(-1)),
		"stack":    New("c").Text("x").StackBelow(`x" onload="`),
	} {
		if d.Check() == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
