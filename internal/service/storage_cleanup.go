package service

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"iter"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// Reports expose aggregate sizes only. Unreferenced previews are a subset
// of thumbnails and video, never part of scheduled deletion.
type StorageReport struct {
	Files     int64 `json:"files"`
	Images    int64 `json:"images"`
	Video     int64 `json:"video"`
	Uploads   int64 `json:"uploads"`
	Temporary int64 `json:"temporary"`
	Expired   int64 `json:"expired"`
	Review    int64 `json:"review"`
}

func (s *AppState) StorageReport(ctx context.Context) (StorageReport, error) {
	var report StorageReport
	assets := store.NewAssets(s.Pool, sqlc.New(s.Pool))
	keys, err := assets.ReferencedStorageKeys(ctx)
	if err != nil {
		return report, err
	}
	ids, err := assets.AllAssetIDs(ctx)
	if err != nil {
		return report, err
	}
	live := map[string]bool{}
	for _, key := range keys {
		live[key] = true
	}
	owners := map[string]bool{}
	for _, id := range ids {
		owners[strconv.FormatInt(id, 10)] = true
	}
	root, err := os.OpenRoot(s.Config.StorageDir())
	if err != nil {
		return report, err
	}
	defer func() { _ = root.Close() }()
	err = fs.WalkDir(root.FS(), ".", func(key string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		size := info.Size()
		switch {
		case strings.HasPrefix(key, "thumbs/"):
			report.Images += size
			owner, _, ok := strings.Cut(strings.TrimPrefix(key, "thumbs/"), "/")
			if _, e := strconv.ParseInt(owner, 10, 64); ok && e == nil && !owners[owner] && !live[key] {
				report.Review += size
			}
		case strings.HasPrefix(key, "video-thumbs/"):
			report.Video += size
			if !live[key] {
				report.Review += size
			}
		default:
			report.Files += size
		}
		return nil
	})
	if err != nil {
		return report, err
	}
	return scanTemps(ctx, s.Config.DataDir, "", nil, report, nil)
}

var (
	sessionName = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,64}$`)
	sessionFile = regexp.MustCompile(`^(owner|chunk-[0-9]{1,6}(\.sha256)?)$`)
	archiveName = regexp.MustCompile(`^[0-9]+-[a-f0-9]{24}\.zip$`)
	tempName    = regexp.MustCompile(`^(cache/assemble-[0-9]+|cache/zips/build-[0-9]+\.zip|video-tmp/video-(src-)?[0-9]+(\.(mp4|webm))?)$`)
)

// GuardChunkUpload excludes the final expiry check while a request is in flight.
func (s *AppState) GuardChunkUpload() func() { s.sessionGuard.RLock(); return s.sessionGuard.RUnlock }

type ExpiredTemp struct {
	Path, Group string
	Size        int64
}

func ExpiredUploads(ctx context.Context, dir string) ([]ExpiredTemp, error) {
	var out []ExpiredTemp
	_, err := scanTemps(ctx, dir, "", nil, StorageReport{}, func(entry ExpiredTemp) {
		if entry.Group == "chunk-sessions" || entry.Group == "assemble-temps" {
			out = append(out, entry)
		}
	})
	return out, err
}

// SweepTemps also handles the opportunistic sweep before a ZIP build.
func (s *AppState) SweepTemps(ctx context.Context, only string) (StorageReport, error) {
	return scanTemps(ctx, s.Config.DataDir, only, &s.sessionGuard, StorageReport{}, nil)
}

// Read a bounded batch at a time, including inside large upload sessions.
func tempEntries(ctx context.Context, root *os.Root, key string) iter.Seq2[fs.DirEntry, error] {
	return func(yield func(fs.DirEntry, error) bool) {
		f, err := root.Open(key)
		if err != nil {
			yield(nil, err)
			return
		}
		defer func() { _ = f.Close() }()
		for {
			if err := ctx.Err(); err != nil {
				yield(nil, err)
				return
			}
			batch, err := f.ReadDir(128)
			for _, d := range batch {
				if !yield(d, nil) {
					return
				}
			}
			if err != nil {
				if !errors.Is(err, io.EOF) {
					yield(nil, err)
				}
				return
			}
		}
	}
}

func scanTemps(ctx context.Context, dir, only string, sessionGuard *sync.RWMutex, report StorageReport, visit func(ExpiredTemp)) (StorageReport, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return report, err
	}
	defer func() { _ = root.Close() }()
	now := time.Now()
	for _, base := range []string{"cache/chunks", "cache/zips", "cache", "video-tmp"} {
		if only != "" && only != base {
			continue
		}
		// Do not traverse a redirected cache directory, even inside the data root.
		if !realDir(root, path.Dir(base)) || !realDir(root, base) {
			continue
		}
		for d, e := range tempEntries(ctx, root, base) {
			if e != nil {
				return report, e
			}
			if ctx.Err() != nil {
				return report, ctx.Err()
			}
			key := path.Join(base, d.Name())
			var candidate ExpiredTemp
			candidate.Path = key
			if base == "cache/chunks" {
				if !d.IsDir() || !sessionName.MatchString(d.Name()) {
					continue
				}
				size, expired := sessionAge(ctx, root, key, now.Add(-24*time.Hour))
				report.Uploads += size
				if !expired {
					continue
				}
				candidate.Group = "chunk-sessions"
				candidate.Size = size
			} else {
				if !d.Type().IsRegular() {
					continue
				}
				ttl := 24 * time.Hour
				switch {
				case base == "cache/zips" && archiveName.MatchString(d.Name()):
					ttl = 30 * time.Minute
					candidate.Group = "zip"
				case tempName.MatchString(key):
					candidate.Group = "temporary"
					if base == "cache" {
						candidate.Group = "assemble-temps"
					}
				default:
					continue
				}
				info, e := root.Lstat(key)
				if errors.Is(e, fs.ErrNotExist) {
					continue
				}
				if e != nil {
					return report, e
				}
				if !info.Mode().IsRegular() {
					continue
				}
				report.Temporary += info.Size()
				if !info.ModTime().Before(now.Add(-ttl)) {
					continue
				}
				candidate.Size = info.Size()
			}
			if sessionGuard != nil {
				if candidate.Group == "chunk-sessions" {
					if !sessionGuard.TryLock() {
						continue
					}
					_, ok := sessionAge(ctx, root, key, now.Add(-24*time.Hour))
					if ok {
						e = root.RemoveAll(key)
					}
					sessionGuard.Unlock()
					if !ok {
						continue
					}
				} else {
					e = root.Remove(key)
				}
				if e != nil && !errors.Is(e, fs.ErrNotExist) {
					return report, e
				}
			}
			report.Expired += candidate.Size
			if visit != nil {
				visit(candidate)
			}
		}
	}
	return report, nil
}

func realDir(root *os.Root, key string) bool {
	info, e := root.Lstat(key)
	return e == nil && info.IsDir()
}

func sessionAge(ctx context.Context, root *os.Root, key string, cutoff time.Time) (int64, bool) {
	info, e := root.Lstat(key)
	if e != nil || !info.IsDir() {
		return 0, false
	}
	expired := info.ModTime().Before(cutoff)
	var size int64
	owner := false
	for d, err := range tempEntries(ctx, root, key) {
		if err != nil || ctx.Err() != nil {
			return size, false
		}
		if !sessionFile.MatchString(d.Name()) || !d.Type().IsRegular() {
			return size, false
		}
		fi, e := root.Lstat(path.Join(key, d.Name()))
		if e != nil || !fi.Mode().IsRegular() {
			return size, false
		}
		size += fi.Size()
		if !fi.ModTime().Before(cutoff) {
			expired = false
		}
		if d.Name() == "owner" {
			owner = true
		}
	}
	return size, owner && expired && ctx.Err() == nil
}
