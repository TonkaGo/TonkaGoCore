// Package eventbus is the durable event bus of the host: after-events of
// element mutations and other occurrences (forms, mail, 404, search
// without hits, logins, failed jobs, custom events of controllers and
// bundles) are written to the outbox table event_log first. A delivery
// worker hands them to the subscribers in id order and keeps a cursor
// per subscriber (event_cursors), so delivery survives restarts and a
// slow or failing subscriber never loses events (at-least-once).
//
// Before-events stay synchronous lifecycle hooks (internal/hooks): they
// may veto a mutation and are not persisted.
package eventbus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// Sources of an event.
const (
	SourceCore       = "core"
	SourcePublic     = "public"     // caused by an anonymous visitor (rate limited)
	SourceController = "controller" // custom event of a page controller (rate limited)
	SourceBundle     = "bundle"
)

const (
	// MaxDepth bounds event chains (a subscriber whose work emits events
	// that trigger it again): deeper events are dropped.
	MaxDepth = 8
	// maxDataBytes bounds the JSON payload of one event.
	maxDataBytes = 16 << 10
	// deliveryLag keeps the worker behind the newest rows: an insert
	// whose id was taken but not yet committed must not be skipped.
	deliveryLag   = 2 * time.Second
	tickInterval  = 2 * time.Second
	batchSize     = 200
	handleTimeout = 30 * time.Second
	maxFailures   = 5
	// lockID keys the advisory lock of the delivery worker
	// (multi-instance: one instance delivers at a time).
	lockID = 190305611
)

var (
	nameRe = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z0-9_-]+){1,5}$`)
	// subscriberRe names a subscription (cursor key).
	subscriberRe = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,63}$`)
	// ErrInvalidName rejects malformed event names.
	ErrInvalidName = errors.New("eventbus: invalid event name")
	// ErrReserved rejects custom or bundle events in a core namespace.
	ErrReserved = errors.New("eventbus: event namespace is reserved")
)

// Reserved namespaces: only the host emits these.
var reserved = []string{"document", "object", "asset", "security", "form", "mail", "page", "search", "job", "system", "custom"}

// Event is one bus event.
type Event struct {
	Username  string         `json:"username,omitempty"` // current name on log reads only
	ID        int64          `json:"id"`
	Name      string         `json:"name"`
	Kind      string         `json:"kind,omitempty"`
	ElementID int64          `json:"element_id,omitempty"`
	Path      string         `json:"path,omitempty"`
	UserID    int64          `json:"user_id,omitempty"`
	Source    string         `json:"source,omitempty"`
	Origin    string         `json:"origin,omitempty"`
	Depth     int            `json:"depth,omitempty"`
	Security  bool           `json:"security,omitempty"`
	Data      map[string]any `json:"data,omitempty"`
	Time      time.Time      `json:"time"`
}

// Handler processes one delivered event; an error retries it (backoff,
// at most maxFailures attempts, then the event is skipped and logged).
type Handler func(ctx context.Context, event Event) error

// Subscription receives the events matching Pattern: a comma list of
// exact names or prefixes ending in ".*" ("*" = every event).
// security.* events reach only subscriptions with Security set.
type Subscription struct {
	Name     string
	Pattern  string
	Security bool
	Handle   Handler
}

// Matches reports whether the subscription wants the event name.
func (s Subscription) Matches(name string) bool {
	if strings.HasPrefix(name, "security.") && !s.Security {
		return false
	}
	return MatchPattern(s.Pattern, name)
}

// MatchPattern matches a comma list of names, "prefix.*" and "*".
func MatchPattern(pattern, name string) bool {
	for _, part := range strings.Split(pattern, ",") {
		part = strings.TrimSpace(part)
		switch {
		case part == "":
		case part == "*":
			return true
		case strings.HasSuffix(part, ".*"):
			if strings.HasPrefix(name, strings.TrimSuffix(part, "*")) {
				return true
			}
		case part == name:
			return true
		}
	}
	return false
}

// ValidName reports a well-formed event name.
func ValidName(name string) bool { return len(name) <= 120 && nameRe.MatchString(name) }

// ReservedName reports a name in a host namespace.
func ReservedName(name string) bool {
	head, _, _ := strings.Cut(name, ".")
	for _, prefix := range reserved {
		if head == prefix {
			return true
		}
	}
	return false
}

type originKey struct{}

type origin struct {
	name  string
	depth int
}

// WithOrigin marks work caused by an event (e.g. an automation run):
// events emitted under this context carry the origin and depth, which
// bounds chains (MaxDepth).
func WithOrigin(ctx context.Context, name string, depth int) context.Context {
	return context.WithValue(ctx, originKey{}, origin{name: name, depth: depth})
}

// OriginFrom returns the origin set with WithOrigin.
func OriginFrom(ctx context.Context) (string, int) {
	if value, ok := ctx.Value(originKey{}).(origin); ok {
		return value.name, value.depth
	}
	return "", 0
}

// Bus persists and delivers events.
type Bus struct {
	pool      *pgxpool.Pool
	mu        sync.RWMutex
	subs      []Subscription
	wake      chan struct{}
	limiter   *limiter
	Retention time.Duration
	lastClean time.Time
}

// New creates the bus on the pool (nil pool: events are dropped).
func New(pool *pgxpool.Pool) *Bus {
	return &Bus{pool: pool, wake: make(chan struct{}, 1), limiter: newLimiter(120, 2), Retention: 30 * 24 * time.Hour}
}

// Subscribe registers a subscription (before Run). A new subscription
// starts after the newest event; it does not replay the history.
func (b *Bus) Subscribe(subscription Subscription) error {
	if !subscriberRe.MatchString(subscription.Name) {
		return fmt.Errorf("eventbus: invalid subscription name %q", subscription.Name)
	}
	if strings.TrimSpace(subscription.Pattern) == "" || subscription.Handle == nil {
		return fmt.Errorf("eventbus: subscription %s needs a pattern and a handler", subscription.Name)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, existing := range b.subs {
		if existing.Name == subscription.Name {
			return fmt.Errorf("eventbus: subscription %s already registered", subscription.Name)
		}
	}
	b.subs = append(b.subs, subscription)
	return nil
}

// Subscriptions lists the registered subscriptions.
func (b *Bus) Subscriptions() []Subscription {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return append([]Subscription(nil), b.subs...)
}

// Emit writes the event to the outbox. Origin and depth come from the
// context; public and controller events are rate limited per name.
// Dropped events (limit, depth) return nil: emitting never fails the
// caller's work because of the bus, except for an invalid name.
func (b *Bus) Emit(ctx context.Context, event Event) error {
	if b == nil {
		return nil
	}
	if !ValidName(event.Name) {
		return ErrInvalidName
	}
	if event.Origin == "" {
		event.Origin, event.Depth = OriginFrom(ctx)
	}
	if event.Depth > MaxDepth {
		slog.WarnContext(ctx, "event chain too deep, dropped", "event", event.Name, "origin", event.Origin)
		return nil
	}
	if event.Source == "" {
		event.Source = SourceCore
	}
	if (event.Source == SourcePublic || event.Source == SourceController) && !b.limiter.allow(event.Name) {
		return nil
	}
	// A bulk operation can encounter many identical permission denials.
	if event.Name == "security.bundle_denied" && !b.limiter.allow(fmt.Sprintf("%s:%d:%v", event.Name, event.UserID, event.Data["bundle"])) {
		return nil
	}
	if strings.HasPrefix(event.Name, "security.") {
		event.Security = true
	}
	if b.pool == nil {
		return nil
	}
	data, err := encodeData(event.Data)
	if err != nil {
		return err
	}
	insertCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := sqlc.New(b.pool).AppendEvent(insertCtx, sqlc.AppendEventParams{
		Name: event.Name, Kind: event.Kind, ElementID: event.ElementID, Path: event.Path, UserID: event.UserID,
		Source: event.Source, Origin: clip(event.Origin, 120), Depth: int32(event.Depth), Security: event.Security, Payload: data,
	}); err != nil {
		slog.WarnContext(ctx, "event log write failed", "event", event.Name, "error", err)
		return nil
	}
	select {
	case b.wake <- struct{}{}:
	default:
	}
	return nil
}

func encodeData(data map[string]any) ([]byte, error) {
	if data == nil {
		return []byte("{}"), nil
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("eventbus: data is not JSON: %w", err)
	}
	if len(raw) > maxDataBytes {
		raw, _ = json.Marshal(map[string]any{"truncated": true, "bytes": len(raw)})
	}
	return raw, nil
}

func clip(value string, max int) string {
	if len(value) <= max {
		return value
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(value[cut]) {
		cut--
	}
	return value[:cut]
}

// Run delivers events until ctx ends.
func (b *Bus) Run(ctx context.Context) {
	if b == nil || b.pool == nil {
		return
	}
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-b.wake:
			// Let the lag pass so the new row becomes deliverable.
			select {
			case <-ctx.Done():
				return
			case <-time.After(deliveryLag + 100*time.Millisecond):
			}
		}
		b.tick(ctx)
	}
}

func (b *Bus) tick(ctx context.Context) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("event bus: delivery panic", "panic", r)
		}
	}()
	conn, err := b.pool.Acquire(ctx)
	if err != nil {
		return
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", lockID).Scan(&locked); err != nil || !locked {
		return
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", lockID)
	}()
	for _, subscription := range b.Subscriptions() {
		if ctx.Err() != nil {
			return
		}
		b.deliver(ctx, conn.Conn(), subscription)
	}
	if time.Since(b.lastClean) > time.Hour && b.Retention > 0 {
		b.lastClean = time.Now()
		if _, err := conn.Exec(ctx, `DELETE FROM event_log WHERE created_at < now() - $1::interval`, fmt.Sprintf("%d seconds", int64(b.Retention.Seconds()))); err != nil {
			slog.Warn("event log cleanup failed", "error", err)
		}
	}
}

type cursor struct {
	lastID   int64
	failures int
	retryAt  *time.Time
}

func (b *Bus) deliver(ctx context.Context, conn *pgx.Conn, subscription Subscription) {
	var cur cursor
	err := conn.QueryRow(ctx, `SELECT last_id, failures, retry_at FROM event_cursors WHERE subscriber = $1`, subscription.Name).
		Scan(&cur.lastID, &cur.failures, &cur.retryAt)
	if errors.Is(err, pgx.ErrNoRows) {
		// New subscriber: start after the newest event.
		_, err = conn.Exec(ctx, `INSERT INTO event_cursors (subscriber, last_id)
			SELECT $1, COALESCE(MAX(id), 0) FROM event_log ON CONFLICT (subscriber) DO NOTHING`, subscription.Name)
		if err != nil {
			slog.Warn("event cursor create failed", "subscriber", subscription.Name, "error", err)
		}
		return
	}
	if err != nil {
		slog.Warn("event cursor read failed", "subscriber", subscription.Name, "error", err)
		return
	}
	if cur.retryAt != nil && time.Now().Before(*cur.retryAt) {
		return
	}
	rows, err := conn.Query(ctx, `SELECT id, name, kind, element_id, path, user_id, source, origin, depth, security, data, created_at
		FROM event_log WHERE id > $1 AND created_at < now() - $2::interval ORDER BY id LIMIT $3`,
		cur.lastID, fmt.Sprintf("%d milliseconds", deliveryLag.Milliseconds()), batchSize)
	if err != nil {
		slog.Warn("event read failed", "subscriber", subscription.Name, "error", err)
		return
	}
	batch, err := scanEvents(rows)
	if err != nil {
		slog.Warn("event scan failed", "subscriber", subscription.Name, "error", err)
		return
	}
	last := cur.lastID
	for _, event := range batch {
		if !subscription.Matches(event.Name) {
			last = event.ID
			continue
		}
		if handleErr := safeHandle(ctx, subscription.Handle, event); handleErr != nil {
			failures := cur.failures + 1
			if failures < maxFailures {
				retry := time.Now().Add(time.Duration(1<<failures) * time.Second)
				b.saveCursor(ctx, conn, subscription.Name, last, failures, handleErr.Error(), &retry)
				return
			}
			slog.Warn("event skipped after retries", "subscriber", subscription.Name, "event", event.Name, "id", event.ID, "error", handleErr)
			cur.failures = 0
			last = event.ID
			b.saveCursor(ctx, conn, subscription.Name, last, 0, fmt.Sprintf("#%d skipped: %s", event.ID, handleErr.Error()), nil)
			continue
		}
		cur.failures = 0
		last = event.ID
	}
	if last != cur.lastID || cur.failures > 0 || cur.retryAt != nil {
		b.saveCursor(ctx, conn, subscription.Name, last, 0, "", nil)
	}
}

func safeHandle(ctx context.Context, handle Handler, event Event) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	handleCtx, cancel := context.WithTimeout(WithOrigin(ctx, event.Origin, event.Depth), handleTimeout)
	defer cancel()
	return handle(handleCtx, event)
}

func (b *Bus) saveCursor(ctx context.Context, conn *pgx.Conn, name string, last int64, failures int, lastError string, retry *time.Time) {
	if _, err := conn.Exec(ctx, `UPDATE event_cursors SET last_id = $2, failures = $3,
		last_error = CASE WHEN $4 = '' AND $3 = 0 THEN last_error ELSE $4 END, retry_at = $5, updated_at = now()
		WHERE subscriber = $1`, name, last, failures, clip(lastError, 500), retry); err != nil {
		slog.Warn("event cursor save failed", "subscriber", name, "error", err)
	}
}

func scanEvents(rows pgx.Rows) ([]Event, error) {
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var event Event
		var data []byte
		if err := rows.Scan(&event.ID, &event.Name, &event.Kind, &event.ElementID, &event.Path, &event.UserID,
			&event.Source, &event.Origin, &event.Depth, &event.Security, &data, &event.Time); err != nil {
			return nil, err
		}
		if len(data) > 2 {
			_ = json.Unmarshal(data, &event.Data)
		}
		out = append(out, event)
	}
	return out, rows.Err()
}

// Filter selects events of the log (newest first).
type Filter struct {
	Actor, BundleKey, SiteKey string
	Since, Until              time.Time
	Name                      string // exact name or "prefix.*"
	Kind                      string
	ElementID                 int64
	BeforeID                  int64
	Limit                     int
	// Security includes security.* events (admins only).
	Security bool
}

// List returns events of the log, newest first.
func (b *Bus) List(ctx context.Context, filter Filter) ([]Event, error) {
	if b == nil || b.pool == nil {
		return []Event{}, nil
	}
	if filter.Limit < 1 || filter.Limit > 500 {
		filter.Limit = 100
	}
	name, prefix := strings.CutSuffix(strings.TrimSpace(filter.Name), "*")
	rows, err := sqlc.New(b.pool).ListEventLog(ctx, sqlc.ListEventLogParams{
		IncludeSecurity: filter.Security, EventName: name, IsPrefix: prefix, Kind: filter.Kind,
		ElementID: filter.ElementID, BeforeID: filter.BeforeID, PageSize: int32(filter.Limit),
		Actor: filter.Actor, BundleKey: filter.BundleKey, SiteKey: filter.SiteKey,
		Since:     pgtype.Timestamptz{Time: filter.Since, Valid: !filter.Since.IsZero()},
		UntilTime: pgtype.Timestamptz{Time: filter.Until, Valid: !filter.Until.IsZero()},
	})
	if err != nil {
		return nil, err
	}
	events := make([]Event, 0, len(rows))
	for _, row := range rows {
		event := Event{ID: row.ID, Name: row.Name, Kind: row.Kind, ElementID: row.ElementID, Path: row.Path,
			UserID: row.UserID, Username: row.Username, Source: row.Source, Origin: row.Origin, Depth: int(row.Depth),
			Security: row.Security, Time: row.CreatedAt.Time}
		if len(row.Data) > 2 {
			_ = json.Unmarshal(row.Data, &event.Data)
		}
		events = append(events, event)
	}
	return events, nil
}

// SubscriberStatus is the delivery state of one subscription.
type SubscriberStatus struct {
	Name      string     `json:"name"`
	Pattern   string     `json:"pattern"`
	LastID    int64      `json:"last_id"`
	Pending   int64      `json:"pending"`
	Failures  int        `json:"failures"`
	LastError string     `json:"last_error,omitempty"`
	RetryAt   *time.Time `json:"retry_at,omitempty"`
}

// Status reports the delivery state of every subscription.
func (b *Bus) Status(ctx context.Context) ([]SubscriberStatus, error) {
	out := []SubscriberStatus{}
	if b == nil || b.pool == nil {
		return out, nil
	}
	for _, subscription := range b.Subscriptions() {
		status := SubscriberStatus{Name: subscription.Name, Pattern: subscription.Pattern}
		err := b.pool.QueryRow(ctx, `SELECT c.last_id, c.failures, c.last_error, c.retry_at,
			(SELECT COUNT(*) FROM event_log e WHERE e.id > c.last_id)
			FROM event_cursors c WHERE c.subscriber = $1`, subscription.Name).
			Scan(&status.LastID, &status.Failures, &status.LastError, &status.RetryAt, &status.Pending)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		out = append(out, status)
	}
	return out, nil
}

// limiter is a token bucket per event name.
type limiter struct {
	mu      sync.Mutex
	burst   float64
	rate    float64 // tokens per second
	buckets map[string]*bucket
}

type bucket struct {
	tokens float64
	last   time.Time
}

func newLimiter(burst, perSecond float64) *limiter {
	return &limiter{burst: burst, rate: perSecond, buckets: map[string]*bucket{}}
}

func (l *limiter) allow(name string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	current, ok := l.buckets[name]
	if !ok {
		if len(l.buckets) > 10000 {
			l.buckets = map[string]*bucket{}
		}
		current = &bucket{tokens: l.burst, last: now}
		l.buckets[name] = current
	}
	current.tokens += now.Sub(current.last).Seconds() * l.rate
	if current.tokens > l.burst {
		current.tokens = l.burst
	}
	current.last = now
	if current.tokens < 1 {
		return false
	}
	current.tokens--
	return true
}

// BundleKeys returns keys with at least one visible event, independent of paging.
func (b *Bus) BundleKeys(ctx context.Context, admin bool, visible func(Event) bool) ([]string, error) {
	keys := []string{}
	if b == nil || b.pool == nil {
		return keys, nil
	}
	rows, err := sqlc.New(b.pool).EventBundleOrigins(ctx, admin)
	if err != nil {
		return nil, fmt.Errorf("read event bundle keys: %w", err)
	}
	for _, row := range rows {
		if len(keys) > 0 && keys[len(keys)-1] == row.BundleKey {
			continue
		}
		e := Event{Kind: row.Kind, Path: row.Path}
		if err := json.Unmarshal(row.Visibility, &e.Data); err != nil {
			return nil, fmt.Errorf("read event scope: %w", err)
		}
		if admin || visible(e) {
			keys = append(keys, row.BundleKey)
		}
	}
	return keys, nil
}
