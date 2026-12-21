package imaging

import (
	"bytes"
	"image"
	"os/exec"
	"strings"
	"testing"
)

func TestSanitizeSVGRemovesActiveAndExternalContent(t *testing.T) {
	input := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="80" onload="alert(1)"><script>alert(2)</script><image href="https://example.invalid/x.png"/><rect width="100" height="60" fill="url(https://example.invalid/#x)"/><path d="M0 0L1 1"/></svg>`)
	sanitized, width, height, err := SanitizeSVG(input)
	if err != nil {
		t.Fatal(err)
	}
	output := string(sanitized)
	for _, forbidden := range []string{"script", "image", "example.invalid", "onload", "alert"} {
		if strings.Contains(strings.ToLower(output), forbidden) {
			t.Fatalf("unsafe SVG content %q survived: %s", forbidden, output)
		}
	}
	if width != 120 || height != 80 || !strings.Contains(output, "path") || !strings.Contains(output, "rect") {
		t.Fatalf("sanitized SVG or dimensions are wrong: %dx%d %s", width, height, output)
	}
}

func TestSanitizeSVGRejectsDTDAndOversizedDimensions(t *testing.T) {
	for _, input := range []string{
		`<!DOCTYPE svg [<!ENTITY x SYSTEM "file:///etc/passwd">]><svg>&x;</svg>`,
		`<svg width="1000000" height="1000000"><rect/></svg>`,
	} {
		if _, _, _, err := SanitizeSVG([]byte(input)); err == nil {
			t.Fatalf("accepted unsafe SVG: %s", input)
		}
	}
}

func TestRasterizeSVGWhenEnabled(t *testing.T) {
	if _, err := exec.LookPath("rsvg-convert"); err != nil {
		t.Skip("librsvg is not installed")
	}
	input := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20"><rect width="40" height="20" fill="#ff0000"/></svg>`)
	output, err := Process(input, Operation{Format: "png", Width: 20, Height: 10, RasterizeSVG: true})
	if err != nil {
		t.Fatal(err)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(output))
	if err != nil || config.Width != 20 || config.Height != 10 {
		t.Fatalf("unexpected rasterized SVG dimensions: %+v, %v", config, err)
	}
}

func TestSVGDocumentBoundary(t *testing.T) {
	for _, s := range []string{"<svg/><svg/>", "text<svg/>", "<svg/>text"} {
		if _, _, _, err := SanitizeSVG([]byte(s)); err == nil {
			t.Error(s)
		}
	}
	if _, _, _, err := SanitizeSVG([]byte("  <svg/>  ")); err != nil {
		t.Fatal(err)
	}
}
