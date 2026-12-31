package service

// Server figures of the studio dashboard: database size, memory, processor
// and disk. The API hands them to administrators only.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

const (
	serverStatsMaxAge  = 2 * time.Second
	databaseSizeMaxAge = time.Minute
	filesSizeMaxAge    = 10 * time.Minute
	databaseTableLimit = 5
	// Without a recent sample the processor load is measured over this time.
	processorProbe     = 250 * time.Millisecond
	processorSampleAge = time.Minute
)

// ServerStats is the payload of GET /dashboard/server. System is nil where
// the figures of the machine cannot be read (other systems than Linux).
type ServerStats struct {
	Database DatabaseStats `json:"database"`
	System   *SystemStats  `json:"system"`
	// Backups is nil when the update script has not reported any.
	Backups *BackupStats `json:"backups"`
}

// BackupStats is the size of the backups next to the installation. The server
// cannot see them and must not: they hold the whole database. The update
// script writes these figures into the data directory.
type BackupStats struct {
	Bytes      int64     `json:"bytes"`
	Count      int       `json:"count"`
	MeasuredAt time.Time `json:"measured_at"`
}

// backupsFile holds the BackupStats in the data directory.
const backupsFile = "backups.json"

func readBackupStats(dataDir string) (*BackupStats, error) {
	file, err := os.OpenInRoot(dataDir, backupsFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	var stats BackupStats
	if err := json.NewDecoder(io.LimitReader(file, 4<<10)).Decode(&stats); err != nil {
		return nil, err
	}
	if stats.Bytes < 0 || stats.Count < 0 {
		return nil, errors.New("negative size of the backups")
	}
	return &stats, nil
}

// DatabaseStats is the size on disk with the largest tables (including their
// indexes).
type DatabaseStats struct {
	Bytes  int64               `json:"bytes"`
	Tables []DatabaseTableSize `json:"tables"`
}

// DatabaseTableSize is the size of one table.
type DatabaseTableSize struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

// SystemStats describes the machine TonkaGo runs on. Percentages refer to all
// processor cores together.
type SystemStats struct {
	AppMemoryBytes   int64   `json:"app_memory_bytes"`
	MemoryTotalBytes int64   `json:"memory_total_bytes"`
	MemoryFreeBytes  int64   `json:"memory_free_bytes"`
	AppCPUPercent    float64 `json:"app_cpu_percent"`
	CPUPercent       float64 `json:"cpu_percent"`
	Cores            int     `json:"cores"`
	DiskTotalBytes   int64   `json:"disk_total_bytes"`
	DiskFreeBytes    int64   `json:"disk_free_bytes"`
	// AppDiskBytes is the size of the data directory, nil until it is measured.
	AppDiskBytes *int64 `json:"app_disk_bytes"`
}

// processorSample holds the counters since start; the load is the difference
// of two samples.
type processorSample struct {
	at          time.Time
	total, idle uint64
	app         time.Duration
	cores       int
}

// load returns the share of the machine and of this process between two
// samples in percent.
func (s processorSample) load(previous processorSample) (machine, app float64) {
	if s.total > previous.total && s.idle >= previous.idle {
		machine = 100 * (1 - float64(s.idle-previous.idle)/float64(s.total-previous.total))
	}
	if elapsed := s.at.Sub(previous.at); elapsed > 0 && s.cores > 0 {
		app = 100 * float64(s.app-previous.app) / float64(elapsed) / float64(s.cores)
	}
	return min(max(machine, 0), 100), min(max(app, 0), 100)
}

// ServerStatsService measures the figures. All callers share one short-lived
// result, so several open dashboards do not add load.
type ServerStatsService struct {
	store   *store.Dashboard
	dataDir string

	mu         sync.Mutex
	stats      ServerStats
	statsAt    time.Time
	databaseAt time.Time
	sample     processorSample
	files      *int64
	filesAt    time.Time
	measuring  bool
}

func NewServerStatsService(dashboard *store.Dashboard, dataDir string) *ServerStatsService {
	return &ServerStatsService{store: dashboard, dataDir: dataDir}
}

// Stats returns the current figures.
func (s *ServerStatsService) Stats(ctx context.Context) (ServerStats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.statsAt.IsZero() && time.Since(s.statsAt) < serverStatsMaxAge {
		return s.stats, nil
	}
	if s.databaseAt.IsZero() || time.Since(s.databaseAt) >= databaseSizeMaxAge {
		bytes, err := s.store.DatabaseSize(ctx)
		if err != nil {
			return ServerStats{}, err
		}
		tables, err := s.store.LargestTables(ctx, databaseTableLimit)
		if err != nil {
			return ServerStats{}, err
		}
		database := DatabaseStats{Bytes: bytes, Tables: make([]DatabaseTableSize, 0, len(tables))}
		for _, table := range tables {
			database.Tables = append(database.Tables, DatabaseTableSize{Name: table.Name, Bytes: table.Bytes})
		}
		s.stats.Database, s.databaseAt = database, time.Now()
	}
	system, err := s.system(ctx)
	if err != nil {
		return ServerStats{}, err
	}
	// The figures are a convenience: a broken file hides only them.
	backups, err := readBackupStats(s.dataDir)
	if err != nil {
		slog.WarnContext(ctx, "size of the backups not readable", "error", err)
	}
	s.stats.Backups = backups
	s.stats.System, s.statsAt = system, time.Now()
	return s.stats, nil
}

func (s *ServerStatsService) system(ctx context.Context) (*SystemStats, error) {
	stats, ok := readSystemStats(s.dataDir)
	if !ok {
		return nil, nil
	}
	previous := s.sample
	if previous.at.IsZero() || time.Since(previous.at) > processorSampleAge {
		if previous, ok = readProcessorSample(); !ok {
			return nil, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(processorProbe):
		}
	}
	current, ok := readProcessorSample()
	if !ok {
		return nil, nil
	}
	s.sample = current
	stats.CPUPercent, stats.AppCPUPercent = current.load(previous)
	stats.Cores = current.cores
	stats.AppDiskBytes = s.filesSize()
	return &stats, nil
}

// filesSize returns the last known size of the data directory. Many files take
// a while to count, so this happens in the background and nobody waits for it.
// The caller holds the lock.
func (s *ServerStatsService) filesSize() *int64 {
	if !s.measuring && (s.filesAt.IsZero() || time.Since(s.filesAt) >= filesSizeMaxAge) {
		s.measuring = true
		go s.measureFiles()
	}
	return s.files
}

func (s *ServerStatsService) measureFiles() {
	size, err := directorySize(s.dataDir)
	if err != nil {
		slog.Warn("data directory not measured", "error", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.measuring, s.filesAt = false, time.Now()
	if err == nil {
		s.files = &size
	}
}

// directorySize adds up the regular files below a directory. Links are not
// followed, files that disappear meanwhile do not count.
func directorySize(directory string) (int64, error) {
	var size int64
	err := filepath.WalkDir(directory, func(_ string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			var info fs.FileInfo
			if info, err = entry.Info(); err == nil {
				size += info.Size()
			}
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	})
	return size, err
}
