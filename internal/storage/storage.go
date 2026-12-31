// Package storage abstracts binary file persistence (ARCHITECTURE.md §8):
// assets live under content-addressed keys, the logical asset path is
// purely a database concern. The local implementation writes into
// TONKAGO_DATA_DIR/storage; an S3 implementation can slot in behind the
// interface later.
package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ErrNotFound reports a missing file.
var ErrNotFound = errors.New("file not found")

// Storage persists binary content by key.
type Storage interface {
	// Save reads from r until EOF, stores the content under the key for
	// the checksum + extension and returns the SHA-256 checksum and size.
	Save(ctx context.Context, r io.Reader, ext string) (checksum string, size int64, err error)
	// SaveKey stores the content under exactly the given logical key
	// (e.g. thumbnail caches under thumbs/<asset>/<config>); unlike Save
	// it does not deduplicate by checksum.
	SaveKey(ctx context.Context, key string, r io.Reader) error
	// Open returns a reader for the stored content.
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	// DeletePrefix removes every stored file under prefix (a directory
	// prefix like "thumbs/42/"); a missing prefix is not an error.
	DeletePrefix(ctx context.Context, prefix string) error
	// Size returns the stored size of one key.
	Size(ctx context.Context, key string) (int64, error)
	// Delete removes the content (garbage collection uses it with a
	// grace period).
	Delete(ctx context.Context, key string) error
	// Exists reports whether the key is stored.
	Exists(ctx context.Context, key string) (bool, error)
}

// Key derives the storage key from the checksum and extension
// (ab/cd/<sha256>.<ext>, ARCHITECTURE.md §8). Services use it to agree
// with the implementation on the same key.
func Key(checksum, ext string) string {
	ext = strings.TrimPrefix(strings.ToLower(ext), ".")
	if ext != "" {
		ext = "." + ext
	}
	return fmt.Sprintf("%s/%s/%s%s", checksum[0:2], checksum[2:4], checksum, ext)
}

// Local stores files in a directory tree on disk.
type Local struct {
	root string
}

// NewLocal creates the root directory if needed.
func NewLocal(root string) (*Local, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("create storage root: %w", err)
	}
	return &Local{root: root}, nil
}

// Stop staging cancelled uploads between reads and before committing the file.
type uploadReader struct {
	ctx context.Context
	src io.Reader
}

func (r uploadReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.src.Read(p)
}

func stage(ctx context.Context, dst io.Writer, src io.Reader) (int64, error) {
	n, err := io.Copy(dst, uploadReader{ctx, src})
	if err == nil {
		err = ctx.Err()
	}
	return n, err
}

// Save stores the content under its checksum key.
func (s *Local) Save(ctx context.Context, r io.Reader, ext string) (string, int64, error) {
	hash := sha256.New()
	temp, err := os.CreateTemp(s.root, "upload-*")
	if err != nil {
		return "", 0, fmt.Errorf("create temp file: %w", err)
	}
	tempPath := temp.Name()
	defer func() { _ = os.Remove(tempPath) }()

	size, err := stage(ctx, io.MultiWriter(temp, hash), r)
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", 0, fmt.Errorf("write content: %w", err)
	}
	checksum := hex.EncodeToString(hash.Sum(nil))
	key := Key(checksum, ext)
	fullPath := filepath.Join(s.root, key)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return "", 0, fmt.Errorf("create storage dir: %w", err)
	}
	// Also when the content exists: the fresh file is safe from RemoveUnused.
	if err := os.Rename(tempPath, fullPath); err != nil {
		return "", 0, fmt.Errorf("store content: %w", err)
	}
	return checksum, size, nil
}

// SaveKey stores the content under exactly the given logical key.
func (s *Local) SaveKey(ctx context.Context, key string, r io.Reader) error {
	if strings.Contains(key, "..") || key == "" {
		return fmt.Errorf("invalid key %q", key)
	}
	temp, err := os.CreateTemp(s.root, "upload-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tempPath := temp.Name()
	defer func() { _ = os.Remove(tempPath) }()

	if _, err := stage(ctx, temp, r); err != nil {
		_ = temp.Close()
		return fmt.Errorf("write content: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("write content: %w", err)
	}
	fullPath := filepath.Join(s.root, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return fmt.Errorf("create storage dir: %w", err)
	}
	if err := os.Rename(tempPath, fullPath); err != nil {
		return fmt.Errorf("store content: %w", err)
	}
	return nil
}

// SaveKeyWithChecksum stores the content under key and additionally
// returns its SHA-256 checksum and size (video renditions).
func (s *Local) SaveKeyWithChecksum(ctx context.Context, key string, r io.Reader) (string, int64, error) {
	if strings.Contains(key, "..") || key == "" {
		return "", 0, fmt.Errorf("invalid key %q", key)
	}
	temp, err := os.CreateTemp(s.root, "upload-*")
	if err != nil {
		return "", 0, fmt.Errorf("create temp file: %w", err)
	}
	tempPath := temp.Name()
	defer func() { _ = os.Remove(tempPath) }()

	hash := sha256.New()
	size, err := stage(ctx, io.MultiWriter(temp, hash), r)
	if err != nil {
		_ = temp.Close()
		return "", 0, fmt.Errorf("write content: %w", err)
	}
	if err := temp.Close(); err != nil {
		return "", 0, fmt.Errorf("write content: %w", err)
	}
	fullPath := filepath.Join(s.root, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return "", 0, fmt.Errorf("create storage dir: %w", err)
	}
	if err := os.Rename(tempPath, fullPath); err != nil {
		return "", 0, fmt.Errorf("store content: %w", err)
	}
	return hex.EncodeToString(hash.Sum(nil)), size, nil
}

// Open returns the stored content.
func (s *Local) Open(_ context.Context, key string) (io.ReadCloser, error) {
	if strings.Contains(key, "..") {
		return nil, ErrNotFound
	}
	file, err := os.Open(filepath.Join(s.root, filepath.FromSlash(key)))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return file, nil
}

// DeletePrefix removes every stored file under prefix (a directory
// prefix like "thumbs/42/"); a missing prefix is not an error.
func (s *Local) DeletePrefix(_ context.Context, prefix string) error {
	if strings.Contains(prefix, "..") {
		return ErrNotFound
	}
	fullPath := filepath.Join(s.root, filepath.FromSlash(prefix))
	if err := os.RemoveAll(fullPath); err != nil {
		return fmt.Errorf("delete prefix: %w", err)
	}
	return nil
}

// DirSizes returns the total bytes of every direct subdirectory under
// prefix (e.g. "thumbs/" → asset id → thumbnail bytes). A missing
// prefix yields an empty map.
func (s *Local) DirSizes(_ context.Context, prefix string) (map[string]int64, error) {
	if strings.Contains(prefix, "..") {
		return nil, ErrNotFound
	}
	base := filepath.Join(s.root, filepath.FromSlash(prefix))
	entries, err := os.ReadDir(base)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]int64{}, nil
		}
		return nil, err
	}
	sizes := make(map[string]int64, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		var total int64
		_ = filepath.WalkDir(filepath.Join(base, entry.Name()), func(_ string, d os.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return nil
			}
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
			return nil
		})
		sizes[entry.Name()] = total
	}
	return sizes, nil
}

// Size returns the stored size of one key.
func (s *Local) Size(_ context.Context, key string) (int64, error) {
	if strings.Contains(key, "..") {
		return 0, ErrNotFound
	}
	info, err := os.Stat(filepath.Join(s.root, filepath.FromSlash(key)))
	if err != nil {
		if os.IsNotExist(err) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	return info.Size(), nil
}

// Delete removes the content.
func (s *Local) Delete(_ context.Context, key string) error {
	if strings.Contains(key, "..") {
		return ErrNotFound
	}
	if err := os.Remove(filepath.Join(s.root, filepath.FromSlash(key))); err != nil {
		if os.IsNotExist(err) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

// unusedAge protects content that is stored but not yet in the database.
const unusedAge = time.Hour

// RemoveUnused removes content that nothing refers to any more and returns the
// freed bytes. Content saved within the last hour stays: an upload of the same
// file may be about to use it. The file is moved away before its age is read,
// so an upload at this very moment writes its own copy.
func (s *Local) RemoveUnused(ctx context.Context, key string) (int64, error) {
	size, err := s.Size(ctx, key)
	if errors.Is(err, ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	path := filepath.Join(s.root, filepath.FromSlash(key))
	aside, err := os.CreateTemp(s.root, "unused-*")
	if err != nil {
		return 0, fmt.Errorf("remove unused: %w", err)
	}
	_ = aside.Close()
	if err := os.Rename(path, aside.Name()); err != nil {
		_ = os.Remove(aside.Name())
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, fmt.Errorf("remove unused: %w", err)
	}
	info, err := os.Stat(aside.Name())
	if err != nil || time.Since(info.ModTime()) < unusedAge {
		if backErr := os.Rename(aside.Name(), path); backErr != nil {
			return 0, fmt.Errorf("remove unused: %w", backErr)
		}
		return 0, err
	}
	if err := os.Remove(aside.Name()); err != nil {
		return 0, fmt.Errorf("remove unused: %w", err)
	}
	return size, nil
}

// Exists reports whether the key is stored.
func (s *Local) Exists(ctx context.Context, key string) (bool, error) {
	_, err := s.Size(ctx, key)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return false, err
}
