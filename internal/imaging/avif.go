package imaging

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func encodeAVIF(ctx context.Context, source image.Image, quality int) (result []byte, resultErr error) {
	encoder, err := exec.LookPath("avifenc")
	if err != nil {
		return nil, fmt.Errorf("avifenc not installed: %w", err)
	}
	dir, err := os.MkdirTemp("", "tonkago-avif-")
	if err != nil {
		return nil, fmt.Errorf("create avif work directory: %w", err)
	}
	input := filepath.Join(dir, "input.png")
	output := filepath.Join(dir, "output.avif")
	defer func() {
		for _, path := range []string{input, output, dir} {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				resultErr = errors.Join(resultErr, fmt.Errorf("remove avif temporary file: %w", err))
			}
		}
	}()
	file, err := os.OpenFile(input, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, fmt.Errorf("create avif input: %w", err)
	}
	if err := png.Encode(file, source); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("write avif input: %w", err)
	}
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("close avif input: %w", err)
	}
	if quality < 1 || quality > 100 {
		quality = 82
	}
	quantizer := (100 - quality) * 63 / 100
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, encoder, "--jobs", "1", "--min", fmt.Sprint(quantizer), "--max", fmt.Sprint(quantizer), input, output)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("avifenc: %w: %s", err, stderr.String())
	}
	info, err := os.Stat(output)
	if err != nil {
		return nil, fmt.Errorf("stat avif output: %w", err)
	}
	if info.Size() > 128*1024*1024 {
		return nil, fmt.Errorf("avif output exceeds size limit")
	}
	data, err := os.ReadFile(output)
	if err != nil {
		return nil, fmt.Errorf("read avif output: %w", err)
	}
	return data, nil
}
