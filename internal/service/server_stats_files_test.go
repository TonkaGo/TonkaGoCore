package service

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDirectorySize(t *testing.T) {
	directory := t.TempDir()
	if err := os.MkdirAll(filepath.Join(directory, "storage", "a"), 0o750); err != nil {
		t.Fatal(err)
	}
	for name, size := range map[string]int{"one": 10, "storage/two": 200, "storage/a/three": 3000} {
		if err := os.WriteFile(filepath.Join(directory, name), make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(directory, "one"), filepath.Join(directory, "link")); err != nil {
		t.Fatal(err)
	}
	if size, err := directorySize(directory); err != nil || size != 3210 {
		t.Errorf("size = %d, %v", size, err)
	}
	if size, err := directorySize(filepath.Join(directory, "missing")); err != nil || size != 0 {
		t.Errorf("missing directory = %d, %v", size, err)
	}
}

// The first call starts the measurement and does not wait for it.
func TestFilesSizeIsMeasuredInTheBackground(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "one"), make([]byte, 10), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewServerStatsService(nil, directory)
	read := func() *int64 {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.filesSize()
	}
	if size := read(); size != nil {
		t.Fatalf("size before the measurement = %d", *size)
	}
	for range 200 {
		if size := read(); size != nil {
			if *size != 10 {
				t.Fatalf("size = %d", *size)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the size never arrived")
}
