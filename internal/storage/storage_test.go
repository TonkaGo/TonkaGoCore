package storage

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveOpenSizeDeleteRoundtrip(t *testing.T) {
	store, err := NewLocal(filepath.Join(t.TempDir(), "storage"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	checksum, size, err := store.Save(ctx, bytes.NewReader([]byte("tonkago-content")), "bin")
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if size != 15 {
		t.Fatalf("size = %d", size)
	}
	if len(checksum) != 64 {
		t.Fatalf("checksum = %s", checksum)
	}
	key := checksum[0:2] + "/" + checksum[2:4] + "/" + checksum + ".bin"
	if got, _ := store.Size(ctx, key); got != 15 {
		t.Fatalf("stored size = %d", got)
	}

	// Same content deduplicates to the same key.
	checksum2, _, err := store.Save(ctx, bytes.NewReader([]byte("tonkago-content")), "bin")
	if err != nil {
		t.Fatalf("save again: %v", err)
	}
	if checksum2 != checksum {
		t.Fatalf("checksums differ: %s vs %s", checksum, checksum2)
	}

	reader, err := store.Open(ctx, key)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	content, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(content) != "tonkago-content" {
		t.Fatalf("content = %q", content)
	}

	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if exists, _ := store.Exists(ctx, key); exists {
		t.Fatal("content must be gone")
	}
	if _, err := store.Open(ctx, key); err == nil {
		t.Fatal("open must fail after delete")
	}
}

func TestRejectsTraversal(t *testing.T) {
	store, err := NewLocal(filepath.Join(t.TempDir(), "storage"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := store.Open(ctx, "../secrets"); err == nil {
		t.Fatal("traversal must be refused")
	}
	if _, err := store.Size(ctx, "../secrets"); err == nil {
		t.Fatal("traversal must be refused")
	}
	if err := store.Delete(ctx, "../secrets"); err == nil {
		t.Fatal("traversal must be refused")
	}
}

func TestSaveKeyStoresContentUnderLogicalKey(t *testing.T) {
	store, err := NewLocal(filepath.Join(t.TempDir(), "storage"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	key := "thumbs/2/thumb/abc.jpeg"

	if err := store.SaveKey(ctx, key, bytes.NewReader([]byte("thumb-content"))); err != nil {
		t.Fatalf("save key: %v", err)
	}
	reader, err := store.Open(ctx, key)
	if err != nil {
		t.Fatalf("open cached thumb: %v", err)
	}
	content, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(content) != "thumb-content" {
		t.Fatalf("content = %q", content)
	}

	// Overwriting the same logical key replaces the content.
	if err := store.SaveKey(ctx, key, bytes.NewReader([]byte("thumb-v2"))); err != nil {
		t.Fatalf("save key again: %v", err)
	}
	reader, err = store.Open(ctx, key)
	if err != nil {
		t.Fatalf("open overwritten thumb: %v", err)
	}
	content, err = io.ReadAll(reader)
	_ = reader.Close()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(content) != "thumb-v2" {
		t.Fatalf("content = %q", content)
	}

	if err := store.SaveKey(ctx, "../escape", bytes.NewReader(nil)); err == nil {
		t.Fatal("traversal key must be refused")
	}
	if err := store.SaveKey(ctx, "", bytes.NewReader(nil)); err == nil {
		t.Fatal("empty key must be refused")
	}
}

func TestSaveWithoutExtension(t *testing.T) {
	root := t.TempDir()
	store, err := NewLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	checksum, size, err := store.Save(context.Background(), bytes.NewReader([]byte("x")), "bin")
	if err != nil || size != 1 {
		t.Fatalf("save = %d, %v", size, err)
	}
	if _, err := os.Stat(filepath.Join(root, checksum[0:2], checksum[2:4], checksum+".bin")); err != nil {
		t.Fatalf("file missing: %v", err)
	}
}

func TestLocalDirSizes(t *testing.T) {
	local, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if sizes, err := local.DirSizes(ctx, "thumbs/"); err != nil || len(sizes) != 0 {
		t.Fatalf("missing prefix = %v, %v", sizes, err)
	}
	for key, body := range map[string]string{
		"thumbs/7/thumb/a.webp": "12345",
		"thumbs/7/other/b.webp": "123",
		"thumbs/9/thumb/c.webp": "1",
	} {
		if err := local.SaveKey(ctx, key, strings.NewReader(body)); err != nil {
			t.Fatal(err)
		}
	}
	sizes, err := local.DirSizes(ctx, "thumbs/")
	if err != nil {
		t.Fatal(err)
	}
	if sizes["7"] != 8 || sizes["9"] != 1 || len(sizes) != 2 {
		t.Fatalf("sizes = %v", sizes)
	}
}
