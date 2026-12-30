package imaging

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// writeFile writes b to a new file under t.TempDir and returns its path.
func writeFile(t *testing.T, name string, b []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return p
}

// TestProbeVideoRefusesPlaylist checks that the input hardening keeps
// ffprobe from following an HLS playlist to another local file: the
// playlist must be refused, not silently read as a video.
func TestProbeVideoRefusesPlaylist(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}
	secret := writeFile(t, "secret.ts", []byte("not really a segment"))
	playlist := writeFile(t, "evil.m3u8",
		[]byte("#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXTINF:1,\n"+secret+"\n#EXT-X-ENDLIST\n"))
	if _, err := ProbeVideo(context.Background(), playlist); err == nil {
		t.Fatal("ProbeVideo accepted an HLS playlist; the format whitelist is not in effect")
	}
	concat := writeFile(t, "evil.txt", []byte("ffconcat version 1.0\nfile "+secret+"\n"))
	if _, err := ProbeVideo(context.Background(), concat); err == nil {
		t.Fatal("ProbeVideo accepted a concat script; the format whitelist is not in effect")
	}
}

// TestVideoWhitelistKeepsRealFormats is a guard that the format
// whitelist still lists the common upload containers, so the hardening
// does not reject legitimate video assets.
func TestVideoWhitelistKeepsRealFormats(t *testing.T) {
	list := strings.Join(videoFormatWhitelist, " ")
	for _, want := range []string{"mp4", "matroska", "webm", "avi", "mov", "mpegts", "flv", "ogg"} {
		if !strings.Contains(list, want) {
			t.Errorf("format whitelist is missing %q: %s", want, list)
		}
	}
	for _, forbidden := range []string{"hls", "concat", "dash"} {
		for _, f := range strings.Split(videoFormatWhitelist[1], ",") {
			if f == forbidden {
				t.Errorf("format whitelist must not contain %q", forbidden)
			}
		}
	}
	if strings.Join(videoProtocolWhitelist, " ") != "-protocol_whitelist file,pipe" {
		t.Errorf("unexpected protocol whitelist: %v", videoProtocolWhitelist)
	}
}
