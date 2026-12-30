// Package imaging provides image processing primitives for TonkaGo.
package imaging

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// VideoTranscodeOptions describes one transcoded rendition of a video
// (editor-style video thumbnails): the output is scaled to the target
// size and encoded as MP4 or WebM.
type VideoTranscodeOptions struct {
	Width          int
	Height         int
	Mode           string // focus | fit | stretch
	Format         string // mp4 | webm
	Quality        int    // 1..100, mapped to CRF
	HighResolution float64
	PreserveColor  bool
}

// VideoInfo is the probed source video geometry.
type VideoInfo struct {
	Width  int
	Height int
}

// FFmpegAvailable reports whether the ffmpeg binary is usable.
func FFmpegAvailable() bool {
	_, err := exec.LookPath("ffmpeg")
	return err == nil
}

// Bounds for the external video tools: an uploaded file must not keep
// ffmpeg busy (or writing) without end.
const (
	videoProbeTimeout     = 30 * time.Second
	videoFrameTimeout     = 2 * time.Minute
	videoTranscodeTimeout = 30 * time.Minute
	videoThreads          = "2"
	videoMaxOutputBytes   = "4294967296" // 4 GiB per rendition
)

// Input hardening for the external video tools. An uploaded asset is a
// single local file, never a playlist: ffmpeg/ffprobe must not be
// talked into opening another protocol (http, tcp, concat, …) or a
// container demuxer (HLS, concat, DASH) that pulls in further files.
// Both guards sit before -i so they apply to the input only; the real
// container formats below still all open normally.
//
//   - protocolWhitelist: file for the input path, pipe for the "-"
//     output of the frame extractor. No http/tcp/concat/data/crypto.
//   - formatWhitelist: the container demuxers an uploaded video may
//     legitimately use. HLS, concat and DASH (which reference external
//     segments or files) are deliberately absent.
var (
	videoProtocolWhitelist = []string{"-protocol_whitelist", "file,pipe"}
	videoFormatWhitelist   = []string{"-format_whitelist", "mov,mp4,m4a,3gp,3g2,mj2,matroska,webm,ogg,avi,mpeg,mpegts,flv,asf,m4v,h264,hevc,mpegvideo"}
)

// ProbeVideo returns the source dimensions via ffprobe.
func ProbeVideo(ctx context.Context, inputPath string) (VideoInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, videoProbeTimeout)
	defer cancel()
	args := append([]string{"-v", "error"}, videoProtocolWhitelist...)
	args = append(args, videoFormatWhitelist...)
	args = append(args,
		"-select_streams", "v:0",
		"-show_entries", "stream=width,height",
		"-of", "csv=p=0", inputPath)
	cmd := exec.CommandContext(ctx, "ffprobe", args...)
	out, err := cmd.Output()
	if err != nil {
		return VideoInfo{}, fmt.Errorf("imaging: probe video %q: %w", filepath.Base(inputPath), err)
	}
	fields := strings.Split(strings.TrimSpace(string(out)), ",")
	if len(fields) < 2 {
		return VideoInfo{}, fmt.Errorf("imaging: probe video %q: unexpected output %q", filepath.Base(inputPath), strings.TrimSpace(string(out)))
	}
	width, wErr := strconv.Atoi(strings.TrimSpace(fields[0]))
	height, hErr := strconv.Atoi(strings.TrimSpace(fields[1]))
	if wErr != nil || hErr != nil || width < 1 || height < 1 {
		return VideoInfo{}, fmt.Errorf("imaging: probe video %q: invalid dimensions", filepath.Base(inputPath))
	}
	return VideoInfo{Width: width, Height: height}, nil
}

// ProbeDuration returns the playing time of a video in seconds (ffprobe).
func ProbeDuration(ctx context.Context, inputPath string) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, videoProbeTimeout)
	defer cancel()
	args := append([]string{"-v", "error"}, videoProtocolWhitelist...)
	args = append(args, videoFormatWhitelist...)
	args = append(args,
		"-show_entries", "format=duration",
		"-of", "csv=p=0", inputPath)
	cmd := exec.CommandContext(ctx, "ffprobe", args...)
	out, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("imaging: probe duration %q: %w", filepath.Base(inputPath), err)
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil || seconds < 0 {
		return 0, fmt.Errorf("imaging: probe duration %q: invalid value", filepath.Base(inputPath))
	}
	return seconds, nil
}

// ExtractVideoFrame extracts a single frame from a video file at the given
// time offset (in seconds) using ffmpeg. The frame is returned as JPEG bytes.
func ExtractVideoFrame(ctx context.Context, inputPath string, frameTime float64) ([]byte, error) {
	if frameTime < 0 {
		frameTime = 0
	}
	ctx, cancel := context.WithTimeout(ctx, videoFrameTimeout)
	defer cancel()
	var buf bytes.Buffer
	args := []string{"-threads", videoThreads}
	args = append(args, videoProtocolWhitelist...)
	args = append(args, videoFormatWhitelist...)
	args = append(args,
		"-ss", strconv.FormatFloat(frameTime, 'f', 3, 64),
		"-i", inputPath,
		"-vframes", "1",
		"-fs", "67108864", // one JPEG frame: 64 MiB is plenty
		"-f", "image2pipe",
		"-vcodec", "mjpeg",
		"-q:v", "2",
		"-",
	)
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	cmd.Stdout = &buf
	cmd.Stderr = nil // suppress ffmpeg noise
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("imaging: extract video frame %q: %w", filepath.Base(inputPath), err)
	}
	if buf.Len() == 0 {
		return nil, fmt.Errorf("imaging: extract video frame %q: empty output", filepath.Base(inputPath))
	}
	return buf.Bytes(), nil
}

// ExtractVideoFrameScaled extracts a poster frame and scales it to the
// target size through the image pipeline operation described by op.
func ExtractVideoFrameScaled(ctx context.Context, inputPath string, frameTime float64, op Operation) ([]byte, error) {
	frame, err := ExtractVideoFrame(ctx, inputPath, frameTime)
	if err != nil {
		return nil, err
	}
	return ProcessContext(ctx, frame, op)
}

// TranscodeVideo writes one transcoded rendition of the source video to
// outputPath. The video is scaled per mode: fit keeps the aspect ratio
// inside the target box, focus crops to fill it, stretch distorts.
// Audio is copied when present.
func TranscodeVideo(ctx context.Context, inputPath, outputPath string, opts VideoTranscodeOptions) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("imaging: transcode video: %w", err)
	}
	scale := opts.HighResolution
	if scale == 0 {
		scale = 1
	}
	width := int(float64(opts.Width) * scale)
	height := int(float64(opts.Height) * scale)
	if width < 2 {
		width = 2
	}
	if height < 2 {
		height = 2
	}
	// Encoders need even dimensions.
	width -= width % 2
	height -= height % 2

	var vf string
	switch opts.Mode {
	case "stretch":
		vf = fmt.Sprintf("scale=%d:%d:flags=lanczos", width, height)
	case "focus", "":
		vf = fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase:flags=lanczos,crop=%d:%d", width, height, width, height)
	default: // fit
		vf = fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease:flags=lanczos,pad=%d:%d:(ow-iw)/2:(oh-ih)/2", width, height, width, height)
	}
	if opts.PreserveColor {
		vf += ",format=yuv420p"
	}

	quality := opts.Quality
	if quality < 1 {
		quality = 82
	}
	crf := 51 - (quality * 39 / 100) // quality 82 -> CRF ~19, 100 -> 12, 1 -> 50
	if crf < 12 {
		crf = 12
	}
	if crf > 40 {
		crf = 40
	}

	// Faststart only applies to MP4 (progressive streaming).
	faststart := opts.Format == "mp4"
	ctx, cancel := context.WithTimeout(ctx, videoTranscodeTimeout)
	defer cancel()
	args := []string{"-threads", videoThreads}
	args = append(args, videoProtocolWhitelist...)
	args = append(args, videoFormatWhitelist...)
	args = append(args,
		"-i", inputPath,
		"-vf", vf,
		"-threads", videoThreads,
		"-fs", videoMaxOutputBytes,
		"-c:v", videoCodec(opts.Format),
		"-crf", strconv.Itoa(crf),
		"-preset", "medium",
		"-pix_fmt", "yuv420p",
	)
	if opts.Format == "webm" {
		args = append(args, "-b:v", "0")
	}
	args = append(args, "-c:a", "aac", "-b:a", "128k", "-movflags", "+faststart")
	_ = faststart
	args = append(args, "-y", outputPath)

	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		tail := stderr.String()
		if len(tail) > 800 {
			tail = tail[len(tail)-800:]
		}
		return fmt.Errorf("imaging: transcode video %q: %w (%s)", filepath.Base(inputPath), err, strings.TrimSpace(tail))
	}
	info, err := os.Stat(outputPath)
	if err != nil {
		return fmt.Errorf("imaging: transcode video %q: %w", filepath.Base(inputPath), err)
	}
	if info.Size() == 0 {
		return fmt.Errorf("imaging: transcode video %q: empty output", filepath.Base(inputPath))
	}
	return nil
}

func videoCodec(format string) string {
	if format == "webm" {
		return "libvpx-vp9"
	}
	return "libx264"
}
