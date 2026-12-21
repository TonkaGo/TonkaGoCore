package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"
)

// Errors returned by the scheduler.
var (
	ErrJobNotFound = errors.New("cron job not found")
	ErrJobRunning  = errors.New("cron job already running")
)

// CronJob is a named recurring task registered with a Scheduler.
// Exactly one of Every (interval) and DailyAt ("HH:MM" local time)
// must be set.
type CronJob struct {
	// Name uniquely identifies the job (bundle jobs are prefixed
	// with the bundle key by the host wiring, e.g. "shop:cleanup").
	Name string
	// Bundle is the owning bundle key ("" for core/project jobs).
	Bundle string
	// Every is the run interval; the first run happens at start.
	Every time.Duration
	// DailyAt is the local time of day ("15:04") for daily runs.
	DailyAt string
	// Run executes one run; the context is cancelled when the
	// scheduler stops. Overlapping runs are skipped, not queued.
	Run func(ctx context.Context) error
}

// JobRun records one execution of a CronJob.
type JobRun struct {
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	DurationMS int64     `json:"duration_ms"`
	Error      string    `json:"error,omitempty"`
	Skipped    bool      `json:"skipped,omitempty"`
}

// ScheduledJob is the public status view of one CronJob.
type ScheduledJob struct {
	Name     string    `json:"name"`
	Bundle   string    `json:"bundle,omitempty"`
	Schedule string    `json:"schedule"`
	Running  bool      `json:"running"`
	Runs     int64     `json:"runs"`
	Skipped  int64     `json:"skipped"`
	NextRun  time.Time `json:"next_run"`
	Last     *JobRun   `json:"last,omitempty"`
}

type scheduledEntry struct {
	job     CronJob
	next    time.Time
	running bool
	runs    int64
	skipped int64
	last    *JobRun
}

// maxLogEntries bounds the in-memory debug log ring.
const maxLogEntries = 200

// leaderProbeInterval bounds how often the multi-instance leader
// probe runs (followers take over within this window).
const leaderProbeInterval = 2 * time.Second

// LogEntry is one scheduler lifecycle record for the debugging
// console (GET /jobs/schedules/logs): run starts, finishes, failures
// (with the error text) and skipped overlaps.
type LogEntry struct {
	Time    time.Time `json:"time"`
	Job     string    `json:"job"`
	Bundle  string    `json:"bundle,omitempty"`
	Level   string    `json:"level"` // info | warn | error
	Message string    `json:"message"`
}

// Scheduler runs registered CronJobs in the background. Run state is
// kept in memory (last run, counters, next run, recent log entries);
// job payloads that must survive restarts belong in the database.
// SetFailureHook reports failed cron runs (event bus: job.failed).
func (s *Scheduler) SetFailureHook(hook func(job, bundle string, err error)) {
	s.mu.Lock()
	s.onFailure = hook
	s.mu.Unlock()
}

type Scheduler struct {
	mu      sync.Mutex
	entries map[string]*scheduledEntry
	order   []string
	logs    []LogEntry
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	started bool

	leaderProbe     func(ctx context.Context) bool
	onFailure       func(job, bundle string, err error)
	leader          bool
	leaderCheckedAt time.Time
}

// NewScheduler creates an empty scheduler (not yet running).
func NewScheduler() *Scheduler {
	return &Scheduler{entries: map[string]*scheduledEntry{}}
}

// Register adds a job; the name must be unique. Jobs registered while
// the scheduler runs participate from their next computed run.
func (s *Scheduler) Register(job CronJob) error {
	if job.Name == "" || job.Run == nil {
		return fmt.Errorf("invalid cron job %q", job.Name)
	}
	if (job.Every > 0) == (job.DailyAt != "") {
		return fmt.Errorf("cron job %q: set exactly one of Every and DailyAt", job.Name)
	}
	if job.DailyAt != "" {
		if _, _, err := parseDaily(job.DailyAt); err != nil {
			return fmt.Errorf("cron job %q: %w", job.Name, err)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.entries[job.Name]; exists {
		return fmt.Errorf("cron job %q already registered", job.Name)
	}
	entry := &scheduledEntry{job: job}
	if s.started {
		entry.next = firstRun(job, time.Now())
	}
	s.entries[job.Name] = entry
	s.order = append(s.order, job.Name)
	return nil
}

// Start begins scheduling under ctx (cancelled on Stop or when ctx
// ends). Interval jobs run once immediately, then per interval.
func (s *Scheduler) Start(ctx context.Context) {
	runCtx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		cancel()
		return
	}
	s.started = true
	s.ctx = runCtx
	s.cancel = cancel
	now := time.Now()
	for _, entry := range s.entries {
		entry.next = firstRun(entry.job, now)
	}
	s.mu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case now := <-ticker.C:
				s.tick(runCtx, now)
			}
		}
	}()
}

// Stop cancels in-flight runs and waits for them to finish.
func (s *Scheduler) Stop() {
	s.mu.Lock()
	cancel := s.cancel
	s.cancel = nil
	s.ctx = nil
	s.started = false
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.wg.Wait()
}

func (s *Scheduler) tick(ctx context.Context, now time.Time) {
	s.mu.Lock()
	var due []*scheduledEntry
	for _, name := range s.order {
		entry := s.entries[name]
		if !now.Before(entry.next) {
			due = append(due, entry)
		}
	}
	probe := s.leaderProbe
	leader := s.leader
	if probe != nil && now.Sub(s.leaderCheckedAt) > leaderProbeInterval {
		s.leaderCheckedAt = now
		s.mu.Unlock()
		probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		leader = probe(probeCtx)
		cancel()
		s.mu.Lock()
		s.leader = leader
	}
	s.mu.Unlock()
	if probe != nil && !leader {
		for _, entry := range due {
			s.skipNotLeader(entry, now)
		}
		return
	}
	for _, entry := range due {
		s.launch(ctx, entry, now)
	}
}

// SetLeaderProbe installs the multi-instance leader check: while it
// reports false, due runs are dropped (counted as skipped) instead
// of executed, so only one instance of a deployment runs the
// periodic jobs. Manual RunNow stays available on every instance.
func (s *Scheduler) SetLeaderProbe(probe func(ctx context.Context) bool) {
	s.mu.Lock()
	s.leaderProbe = probe
	s.leader = probe == nil
	s.mu.Unlock()
}

// skipNotLeader drops one due run because another instance leads.
func (s *Scheduler) skipNotLeader(entry *scheduledEntry, now time.Time) {
	s.mu.Lock()
	entry.skipped++
	entry.last = &JobRun{StartedAt: now, FinishedAt: now, Skipped: true}
	entry.next = nextAfter(entry.job, now)
	s.mu.Unlock()
	s.recordLog(LogEntry{Time: now, Job: entry.job.Name, Bundle: entry.job.Bundle, Level: "warn", Message: "skipped (not leader)"})
}

// launch starts a run unless one is already active (then the tick is
// counted as skipped). It reports whether a run started.
func (s *Scheduler) launch(ctx context.Context, entry *scheduledEntry, now time.Time) bool {
	s.mu.Lock()
	if entry.running {
		entry.skipped++
		entry.last = &JobRun{StartedAt: now, FinishedAt: now, Skipped: true}
		entry.next = nextAfter(entry.job, now)
		s.mu.Unlock()
		s.recordLog(LogEntry{Time: now, Job: entry.job.Name, Bundle: entry.job.Bundle, Level: "warn", Message: "skipped (previous run still active)"})
		return false
	}
	entry.running = true
	entry.next = nextAfter(entry.job, now)
	job := entry.job
	s.mu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		started := time.Now()
		s.recordLog(LogEntry{Time: started, Job: job.Name, Bundle: job.Bundle, Level: "info", Message: "started"})
		runErr := callCronRun(ctx, job)
		s.mu.Lock()
		entry.running = false
		entry.runs++
		entry.last = &JobRun{
			StartedAt:  started,
			FinishedAt: time.Now(),
			DurationMS: time.Since(started).Milliseconds(),
			Error:      errText(runErr),
		}
		s.mu.Unlock()
		if runErr != nil {
			slog.Warn("cron job failed", "job", job.Name, "error", runErr)
			s.mu.Lock()
			onFailure := s.onFailure
			s.mu.Unlock()
			if onFailure != nil {
				onFailure(job.Name, job.Bundle, runErr)
			}
			s.recordLog(LogEntry{Time: time.Now(), Job: job.Name, Bundle: job.Bundle, Level: "error", Message: errText(runErr)})
		} else {
			s.recordLog(LogEntry{Time: time.Now(), Job: job.Name, Bundle: job.Bundle, Level: "info", Message: fmt.Sprintf("ok (%d ms)", time.Since(started).Milliseconds())})
		}
	}()
	return true
}

type cronNameKey struct{}

// CronName associates mutations with an existing scheduler run.
func CronName(ctx context.Context) string {
	name, _ := ctx.Value(cronNameKey{}).(string)
	return name
}

func callCronRun(ctx context.Context, job CronJob) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic: %v", recovered)
		}
	}()
	return job.Run(context.WithValue(ctx, cronNameKey{}, job.Name))
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return "Job failed."
}

// RunNow triggers one immediate run of a registered job.
func (s *Scheduler) RunNow(name string) error {
	s.mu.Lock()
	entry, ok := s.entries[name]
	ctx := s.ctx
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("%w: %s", ErrJobNotFound, name)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if !s.launch(ctx, entry, time.Now()) {
		return ErrJobRunning
	}
	return nil
}

// Status returns a snapshot of all scheduled jobs, sorted by name.
func (s *Scheduler) Status() []ScheduledJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]ScheduledJob, 0, len(s.entries))
	for _, entry := range s.entries {
		schedule := entry.job.DailyAt
		if entry.job.Every > 0 {
			schedule = entry.job.Every.String()
		}
		job := ScheduledJob{
			Name:     entry.job.Name,
			Bundle:   entry.job.Bundle,
			Schedule: schedule,
			Running:  entry.running,
			Runs:     entry.runs,
			Skipped:  entry.skipped,
			NextRun:  entry.next,
		}
		if entry.last != nil {
			last := *entry.last
			job.Last = &last
		}
		result = append(result, job)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}

func (s *Scheduler) recordLog(entry LogEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logs = append(s.logs, entry)
	if len(s.logs) > maxLogEntries {
		s.logs = append([]LogEntry(nil), s.logs[len(s.logs)-maxLogEntries:]...)
	}
}

// Logs returns the newest scheduler log entries first (max 200).
func (s *Scheduler) Logs(limit int) []LogEntry {
	if limit < 1 {
		limit = 100
	}
	if limit > maxLogEntries {
		limit = maxLogEntries
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]LogEntry, 0, min(limit, len(s.logs)))
	for i := len(s.logs) - 1; i >= 0 && len(result) < limit; i-- {
		result = append(result, s.logs[i])
	}
	return result
}

// firstRun computes the first due time after scheduler start.
func firstRun(job CronJob, now time.Time) time.Time {
	if job.Every > 0 {
		return now
	}
	return nextAfter(job, now.Add(-time.Second))
}

// nextAfter returns the next due time strictly after from.
func nextAfter(job CronJob, from time.Time) time.Time {
	if job.Every > 0 {
		return from.Add(job.Every)
	}
	hour, minute, _ := parseDaily(job.DailyAt)
	next := time.Date(from.Year(), from.Month(), from.Day(), hour, minute, 0, 0, from.Location())
	if !next.After(from) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

func parseDaily(value string) (hour, minute int, err error) {
	parsed, err := time.Parse("15:04", value)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid daily time %q (want HH:MM)", value)
	}
	return parsed.Hour(), parsed.Minute(), nil
}
