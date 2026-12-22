package service

import (
	"errors"
	"fmt"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStorageExpiry(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-48 * time.Hour)
	put := func(key string) {
		p := filepath.Join(dir, key)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte("1"), 0600); e != nil {
			t.Fatal(e)
		}
		if e := os.Chtimes(p, old, old); e != nil {
			t.Fatal(e)
		}
	}
	stale := []string{"cache/assemble-123", "cache/zips/1-1234567890abcdef12345678.zip", "video-tmp/video-src-12", "cache/chunks/abcdefgh/owner", "cache/chunks/abcdefgh/chunk-0"}
	protected := []string{"storage/aa/original", "storage/thumbs/42/x/a.webp", "storage/video-thumbs/42/x/a.mp4", "cache/chunks/active123/owner", "cache/chunks/active123/chunk-0", "cache/chunks/unknown1/owner", "cache/chunks/unknown1/custom", "cache/zips/other.zip", "video-tmp/readme"}
	for _, k := range stale {
		put(k)
	}
	for _, k := range protected {
		put(k)
	}
	now := time.Now()
	if e := os.Chtimes(filepath.Join(dir, "cache/chunks/active123/chunk-0"), now, now); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"abcdefgh", "active123", "unknown1"} {
		if e := os.Chtimes(filepath.Join(dir, "cache/chunks", name), old, old); e != nil {
			t.Fatal(e)
		}
	}
	result, e := ExpiredUploads(t.Context(), dir)
	if e != nil || len(result) != 2 {
		t.Fatalf("dry run %+v %v", result, e)
	}
	state := AppState{Config: Config{DataDir: dir}}
	release := state.GuardChunkUpload()
	_, e = state.SweepTemps(t.Context(), "cache/chunks")
	release()
	if e != nil {
		t.Fatal(e)
	}
	for _, k := range stale {
		if _, e := os.Stat(filepath.Join(dir, k)); e != nil {
			t.Fatal(e)
		}
	}
	report, e := state.SweepTemps(t.Context(), "")
	if e != nil || report.Expired != int64(len(stale)) {
		t.Fatalf("sweep %+v %v", report, e)
	}
	for _, k := range protected {
		if _, e := os.Stat(filepath.Join(dir, k)); e != nil {
			t.Fatal(e)
		}
	}
	for _, k := range stale {
		if _, e := os.Stat(filepath.Join(dir, k)); !errors.Is(e, os.ErrNotExist) {
			t.Fatalf("still present %s", k)
		}
	}
}

func TestStorageReport(t *testing.T) {
	db := dbtest.New(t)
	state := AppState{Pool: db.Pool, Config: Config{DataDir: t.TempDir()}}
	for _, k := range []string{"thumbs/999999/p/x.png", "video-thumbs/999999/p/x.mp4", "aa/bb/file.png"} {
		p := filepath.Join(state.Config.StorageDir(), k)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte("abc"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	report, e := state.StorageReport(t.Context())
	if e != nil || report.Review != 6 || report.Video != 3 || report.Files != 3 || report.Images != 3 || report.Expired != 0 {
		t.Fatalf("%+v %v", report, e)
	}
}

func TestSweepTempBatches(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "cache")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-48 * time.Hour)
	for i := range 300 {
		name := filepath.Join(root, fmt.Sprintf("assemble-%d", i))
		if err := os.WriteFile(name, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(name, old, old); err != nil {
			t.Fatal(err)
		}
	}
	s := AppState{Config: Config{DataDir: dir}}
	report, err := s.SweepTemps(t.Context(), "cache")
	if err != nil || report.Expired != 300 {
		t.Fatal(report, err)
	}
}
