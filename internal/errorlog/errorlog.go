// Package errorlog keeps warnings and errors of the server log for the
// studio. It only sees records that the privacy filter of the server log
// has already cleaned (internal/bootstrap).
package errorlog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

const (
	// Retention is how long an entry stays after its last occurrence.
	Retention = 30 * 24 * time.Hour

	maxRows       = 10000
	maxPending    = 500
	flushInterval = 5 * time.Second
)

// Attributes that tell two problems with the same message apart. IDs are
// left out, otherwise every element would create its own entry.
var identity = []string{"error_type", "error_code", "route", "bundle", "job", "operation", "kind", "event"}

// Entry is one problem of one day.
type Entry struct {
	ID        int64          `json:"id"`
	Level     string         `json:"level"`
	Message   string         `json:"message"`
	Source    string         `json:"source,omitempty"`
	Details   map[string]any `json:"details,omitempty"`
	Count     int64          `json:"count"`
	FirstSeen time.Time      `json:"first_seen"`
	LastSeen  time.Time      `json:"last_seen"`

	fingerprint string
}

// Recorder collects entries in memory and writes them in batches, so
// logging never waits for the database.
type Recorder struct {
	mu      sync.Mutex
	pending map[string]*Entry
	pool    *pgxpool.Pool
}

// New creates a recorder. It collects until Start provides the database.
func New() *Recorder { return &Recorder{pending: map[string]*Entry{}} }

// Handler is the slog handler behind the privacy filter.
func (r *Recorder) Handler() slog.Handler { return handler{recorder: r} }

type handler struct {
	recorder *Recorder
	attrs    []slog.Attr
}

func (h handler) Enabled(_ context.Context, level slog.Level) bool { return level >= slog.LevelWarn }

func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	h.attrs = append(h.attrs[:len(h.attrs):len(h.attrs)], attrs...)
	return h
}

func (h handler) WithGroup(string) slog.Handler { return h }

func (h handler) Handle(_ context.Context, record slog.Record) error {
	entry := &Entry{Level: "error", Message: clip(record.Message, 500), Details: map[string]any{}, Count: 1, FirstSeen: record.Time.UTC()}
	if record.Level < slog.LevelError {
		entry.Level = "warning"
	}
	if record.PC != 0 {
		frame, _ := runtime.CallersFrames([]uintptr{record.PC}).Next()
		if frame.File != "" {
			// The package folder and file, never the path of the build machine.
			entry.Source = fmt.Sprintf("%s/%s:%d", filepath.Base(filepath.Dir(frame.File)), filepath.Base(frame.File), frame.Line)
		}
	}
	add := func(attr slog.Attr) bool {
		switch value := attr.Value.Resolve(); value.Kind() {
		case slog.KindString:
			entry.Details[attr.Key] = clip(value.String(), 200)
		case slog.KindInt64, slog.KindUint64, slog.KindBool:
			entry.Details[attr.Key] = value.Any()
		}
		return true
	}
	for _, attr := range h.attrs {
		add(attr)
	}
	record.Attrs(add)
	h.recorder.add(entry)
	return nil
}

func clip(value string, limit int) string {
	value = strings.ReplaceAll(strings.ToValidUTF8(value, ""), "\x00", "")
	if runes := []rune(value); len(runes) > limit {
		return string(runes[:limit])
	}
	return value
}

func (r *Recorder) add(entry *Entry) {
	if entry.FirstSeen.IsZero() {
		entry.FirstSeen = time.Now().UTC()
	}
	entry.LastSeen = entry.FirstSeen
	parts := []string{entry.Level, entry.Message, entry.Source}
	for _, key := range identity {
		parts = append(parts, fmt.Sprint(entry.Details[key]))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	entry.fingerprint = hex.EncodeToString(sum[:])
	r.mu.Lock()
	defer r.mu.Unlock()
	r.merge(entry)
}

// merge needs the lock.
func (r *Recorder) merge(entry *Entry) {
	key := entry.FirstSeen.Format(time.DateOnly) + entry.fingerprint
	known := r.pending[key]
	if known == nil {
		// The server log still has what does not fit here.
		if len(r.pending) < maxPending {
			r.pending[key] = entry
		}
		return
	}
	known.Count += entry.Count
	if entry.FirstSeen.Before(known.FirstSeen) {
		known.FirstSeen = entry.FirstSeen
	}
	if !entry.LastSeen.Before(known.LastSeen) {
		known.LastSeen, known.Details = entry.LastSeen, entry.Details
	}
}

// Start writes the collected entries until the returned function is
// called; that function writes the rest and must run before the pool closes.
func (r *Recorder) Start(pool *pgxpool.Pool) (stop func()) {
	r.mu.Lock()
	r.pool = pool
	r.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(flushInterval)
		defer ticker.Stop()
		var cleaned time.Time
		failing := false
		for {
			err := r.Flush(ctx)
			if err == nil && time.Since(cleaned) > time.Hour {
				cleaned = time.Now()
				err = r.prune(ctx, cleaned.Add(-Retention), maxRows)
			}
			// Below the recorded levels, so a failure cannot feed itself.
			if err != nil && !failing && ctx.Err() == nil {
				slog.Info("error log could not be written", "error", err)
			}
			failing = err != nil
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return func() {
		cancel()
		<-done
		last, release := context.WithTimeout(context.Background(), 3*time.Second)
		defer release()
		_ = r.Flush(last)
	}
}

// Flush writes the collected entries. What cannot be written is kept.
func (r *Recorder) Flush(ctx context.Context) error {
	r.mu.Lock()
	pool, batch := r.pool, r.pending
	if pool == nil || len(batch) == 0 {
		r.mu.Unlock()
		return nil
	}
	r.pending = map[string]*Entry{}
	r.mu.Unlock()
	queries := sqlc.New(pool)
	var failed error
	for key, entry := range batch {
		if failed == nil {
			details, err := json.Marshal(entry.Details)
			if err != nil {
				details = []byte("{}")
			}
			failed = queries.RecordError(ctx, sqlc.RecordErrorParams{
				Day:         pgtype.Date{Time: entry.FirstSeen, Valid: true},
				Fingerprint: entry.fingerprint, Level: entry.Level, Message: entry.Message, Source: entry.Source,
				Details: details, Count: entry.Count, FirstSeen: timestamp(entry.FirstSeen), LastSeen: timestamp(entry.LastSeen),
			})
			if failed == nil {
				delete(batch, key)
			}
		}
	}
	if failed != nil {
		r.mu.Lock()
		for _, entry := range batch {
			r.merge(entry)
		}
		r.mu.Unlock()
		return fmt.Errorf("write error log: %w", failed)
	}
	return nil
}

func (r *Recorder) prune(ctx context.Context, oldest time.Time, rows int32) error {
	return sqlc.New(r.pool).PruneErrorLog(ctx, sqlc.PruneErrorLogParams{Oldest: timestamp(oldest), MaxRows: rows})
}

func timestamp(value time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value, Valid: !value.IsZero()}
}

// Filter narrows List. BeforeTime and BeforeID are the last visible entry.
type Filter struct {
	Level, Search, Origin    string
	Since, Until, BeforeTime time.Time
	BeforeID                 int64
	Limit                    int
}

// List returns the entries, latest occurrence first.
func (r *Recorder) List(ctx context.Context, filter Filter) ([]Entry, error) {
	if r == nil {
		return []Entry{}, nil
	}
	r.mu.Lock()
	pool := r.pool
	r.mu.Unlock()
	if pool == nil {
		return []Entry{}, nil
	}
	if filter.Limit < 1 || filter.Limit > 500 {
		filter.Limit = 100
	}
	rows, err := sqlc.New(pool).ListErrorLog(ctx, sqlc.ListErrorLogParams{
		Level: filter.Level, Search: filter.Search, Origin: filter.Origin, Since: timestamp(filter.Since), UntilTime: timestamp(filter.Until),
		BeforeTime: timestamp(filter.BeforeTime), BeforeID: filter.BeforeID, PageSize: int32(filter.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("read error log: %w", err)
	}
	entries := make([]Entry, 0, len(rows))
	for _, row := range rows {
		entry := Entry{ID: row.ID, Level: row.Level, Message: row.Message, Source: row.Source, Count: row.Count,
			FirstSeen: row.FirstSeen.Time, LastSeen: row.LastSeen.Time}
		if err := json.Unmarshal(row.Details, &entry.Details); err != nil {
			return nil, fmt.Errorf("read error log details: %w", err)
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// Bundles includes sources outside the current page, search and time window.
func (r *Recorder) Bundles(ctx context.Context) ([]string, error) {
	if r == nil {
		return []string{}, nil
	}
	r.mu.Lock()
	pool := r.pool
	r.mu.Unlock()
	if pool == nil {
		return []string{}, nil
	}
	keys, err := sqlc.New(pool).ErrorLogBundles(ctx)
	if err != nil {
		return nil, fmt.Errorf("list error log sources: %w", err)
	}
	if keys == nil {
		keys = []string{}
	}
	return keys, nil
}
