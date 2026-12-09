package imaging

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/tiff"
)

func TestThumbnailAdditionalFormats(t *testing.T) {
	input := solid(10, 10, color.RGBA{R: 100, A: 255})
	for _, format := range []string{"gif", "tiff"} {
		t.Run(format, func(t *testing.T) {
			output, err := Process(input, Operation{Format: format, Width: 5, Height: 5})
			if err != nil {
				t.Fatal(err)
			}

			var decoded image.Image
			switch format {
			case "gif":
				decoded, err = gif.Decode(bytes.NewReader(output))
			case "tiff":
				decoded, err = tiff.Decode(bytes.NewReader(output))
			}
			if err != nil || decoded.Bounds().Dx() != 5 || decoded.Bounds().Dy() != 5 {
				t.Fatalf("cannot decode %s output: %v", format, err)
			}
		})
	}
}

func TestAVIFOutput(t *testing.T) {
	if _, err := exec.LookPath("avifenc"); err != nil {
		t.Skip("avifenc is not installed")
	}

	decoder, err := exec.LookPath("avifdec")
	if err != nil {
		t.Fatal("avifdec is required to verify output", err)
	}
	output, err := Process(solid(10, 10, color.RGBA{R: 100, A: 255}), Operation{
		Format: "avif", Width: 5, Height: 5, Quality: 80,
	})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	input, decoded := filepath.Join(dir, "test.avif"), filepath.Join(dir, "test.png")
	if err := os.WriteFile(input, output, 0600); err != nil {
		t.Fatal(err)
	}
	if data, err := exec.Command(decoder, input, decoded).CombinedOutput(); err != nil {
		t.Fatalf("avifdec: %v: %s", err, data)
	}
	pngData, err := os.ReadFile(decoded)
	if err != nil {
		t.Fatal(err)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(pngData))
	if err != nil || config.Width != 5 || config.Height != 5 {
		t.Fatalf("unexpected decoded AVIF dimensions: %+v, %v", config, err)
	}
}

func TestForceICCConvertsToSRGB(t *testing.T) {
	if _, _, err := findImageMagick(); err != nil {
		t.Skip("ImageMagick is not installed")
	}
	output, err := Process(solid(10, 10, color.RGBA{R: 100, A: 255}), Operation{
		Format: "png", Width: 5, Height: 5, ForceICC: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(output))
	if err != nil || config.Width != 5 || config.Height != 5 {
		t.Fatalf("unexpected ICC-processed image dimensions: %+v, %v", config, err)
	}
}

func TestMetadataIsPreservedWhenRequested(t *testing.T) {
	exiftool, err := exec.LookPath("exiftool")
	if err != nil {
		t.Skip("exiftool is not installed")
	}
	input := solid(10, 10, color.RGBA{R: 100, A: 255})
	dir := t.TempDir()
	source := filepath.Join(dir, "source.png")
	if err := os.WriteFile(source, input, 0600); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(exiftool, "-overwrite_original", "-ImageDescription=TonkaGo metadata test", source).CombinedOutput(); err != nil {
		t.Fatalf("add source metadata: %v: %s", err, output)
	}
	input, err = os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	output, err := Process(input, Operation{Format: "png", Width: 5, Height: 5, PreserveMetadata: true})
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "target.png")
	if err := os.WriteFile(target, output, 0600); err != nil {
		t.Fatal(err)
	}
	metadata, err := exec.Command(exiftool, "-s3", "-ImageDescription", target).Output()
	if err != nil || strings.TrimSpace(string(metadata)) != "TonkaGo metadata test" {
		t.Fatalf("metadata was not preserved: %q, %v", metadata, err)
	}
}
