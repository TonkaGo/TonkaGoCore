package imaging

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const maxEncodedImageBytes = 128 * 1024 * 1024

func normalizeICCToSRGB(ctx context.Context, data []byte) (result []byte, resultErr error) {
	command, prefix, err := findImageMagick()
	if err != nil {
		return nil, fmt.Errorf("ICC processing requires ImageMagick: %w", err)
	}
	dir, err := os.MkdirTemp("", "tonkago-icc-")
	if err != nil {
		return nil, fmt.Errorf("create ICC work directory: %w", err)
	}
	input := filepath.Join(dir, "source")
	output := filepath.Join(dir, "output.png")
	defer func() {
		resultErr = errors.Join(resultErr, removeImageTemp(dir, input, output))
	}()
	if err := os.WriteFile(input, data, 0600); err != nil {
		return nil, fmt.Errorf("write ICC input: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	args := append(prefix, "-limit", "memory", "256MiB", "-limit", "map", "512MiB", input, "-colorspace", "sRGB", "-strip", output)
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, command, args...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("convert image through sRGB: %w: %s", err, stderr.String())
	}
	return readLimitedImage(output)
}

func copyImageMetadata(ctx context.Context, source, output []byte, format string, keepMetadata, preserveColor, forceICC bool) (result []byte, resultErr error) {
	if !keepMetadata && !preserveColor {
		return output, nil
	}
	if looksLikeSVG(source) {
		if preserveColor {
			return nil, fmt.Errorf("preserving an ICC profile from SVG is not supported")
		}
		return output, nil
	}
	exiftool, err := exec.LookPath("exiftool")
	if err != nil {
		return nil, fmt.Errorf("metadata preservation requires exiftool: %w", err)
	}
	extension, err := outputExtension(format)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "tonkago-metadata-")
	if err != nil {
		return nil, fmt.Errorf("create metadata work directory: %w", err)
	}
	input := filepath.Join(dir, "source")
	target := filepath.Join(dir, "thumbnail."+extension)
	defer func() {
		resultErr = errors.Join(resultErr, removeImageTemp(dir, input, target))
	}()
	if err := os.WriteFile(input, source, 0600); err != nil {
		return nil, fmt.Errorf("write metadata source: %w", err)
	}
	if err := os.WriteFile(target, output, 0600); err != nil {
		return nil, fmt.Errorf("write metadata target: %w", err)
	}
	args := []string{"-overwrite_original", "-TagsFromFile", input}
	if keepMetadata {
		args = append(args, "-all:all")
		if forceICC {
			args = append(args, "--ICC_Profile")
		}
	} else if preserveColor {
		args = append(args, "-ICC_Profile")
	}
	args = append(args, target)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, exiftool, args...)
	cmd.Stdout = io.Discard
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("copy image metadata: %w: %s", err, stderr.String())
	}
	return readLimitedImage(target)
}

func findImageMagick() (string, []string, error) {
	if command, err := exec.LookPath("magick"); err == nil {
		return command, []string{"convert"}, nil
	}
	if command, err := exec.LookPath("convert"); err == nil {
		return command, nil, nil
	}
	return "", nil, fmt.Errorf("ImageMagick executable not found")
}

func outputExtension(format string) (string, error) {
	switch format {
	case "jpeg":
		return "jpg", nil
	case "png", "gif", "webp", "tiff", "avif":
		return format, nil
	default:
		return "", fmt.Errorf("unsupported image output format %q for metadata preservation", format)
	}
}

func readLimitedImage(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat image output: %w", err)
	}
	if info.Size() < 1 || info.Size() > maxEncodedImageBytes {
		return nil, fmt.Errorf("encoded image exceeds size limit")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read image output: %w", err)
	}
	return data, nil
}

func removeImageTemp(dir string, paths ...string) error {
	var cleanupErr error
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("remove temporary image %q: %w", path, err))
		}
	}
	if err := os.Remove(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
		cleanupErr = errors.Join(cleanupErr, fmt.Errorf("remove temporary image directory %q: %w", dir, err))
	}
	return cleanupErr
}
