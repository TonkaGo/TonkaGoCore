// Package jobs runs asynchronous background jobs (editor-style
// execution engine): batch operations, re-indexing and similar work
// report their progress through the hub so the studio can show live
// status, and every job can be cancelled.
package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/events"
)

// Job status values.
const (
	StatusPending   = "pending"
	StatusRunning   = "running"
	StatusDone      = "done"
	StatusError     = "error"
	StatusCancelled = "cancelled"
)

// Job is the public view of one background job.
type Job struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	UserID     int64          `json:"user_id,omitempty"`
	Status     string         `json:"status"`
	Percent    int            `json:"percent"`
	Message    string         `json:"message,omitempty"`
	Error      string         `json:"error,omitempty"`
	Data       map[string]any `json:"data,omitempty"`
	StartedAt  time.Time      `json:"started_at"`
	FinishedAt *time.Time     `json:"finished_at,omitempty"`
}

// jobState is the internal, mutable bookkeeping behind a Job view.
type jobState struct {
	view   Job
	cancel context.CancelFunc
	mu     sync.Mutex
}

// Manager starts and tracks background jobs. Emit (optional) receives
// progress and completion events for the studio.
type Manager struct {
	mu     sync.RWMutex
	jobs   map[string]*jobState
	order  []string
	emit   func(events.Event)
	closed bool
}

// NewManager creates the job manager; emit may be nil (no events).
func NewManager(emit func(events.Event)) *Manager {
	return &Manager{jobs: map[string]*jobState{}, emit: emit}
}

// Reporter is handed to a job function: report progress in percent
// (0-100) and an optional human message.
type Reporter func(percent int, message string)

// RunFunc is the job body; returning an error marks the job failed.
type RunFunc func(ctx context.Context, report Reporter) error

// Start registers and runs a job in the background. The returned id
// identifies the job for status and cancellation.
func (m *Manager) Start(name string, run RunFunc) (string, error) {
	return m.StartOwned(0, name, run)
}

// StartOwned registers a job attributable to a user (0 = system).
func (m *Manager) StartOwned(userID int64, name string, run RunFunc) (string, error) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return "", fmt.Errorf("job manager closed")
	}
	id, err := newJobID()
	if err != nil {
		m.mu.Unlock()
		return "", err
	}
	ctx, cancel := context.WithCancel(context.Background())
	state := &jobState{
		view: Job{
			UserID:    userID,
			ID:        id,
			Name:      name,
			Status:    StatusRunning,
			StartedAt: time.Now().UTC(),
		},
		cancel: cancel,
	}
	m.jobs[id] = state
	m.order = append(m.order, id)
	emit := m.emit
	m.mu.Unlock()

	m.emitJob(emit, state, StatusRunning, 0, "")
	go func() {
		err := run(ctx, func(percent int, message string) {
			m.update(state, "", percent, message)
		})
		m.finish(state, err)
	}()
	return id, nil
}

// List returns a snapshot of all jobs, newest first.
func (m *Manager) List() []Job {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]Job, 0, len(m.order))
	for index := len(m.order) - 1; index >= 0; index-- {
		state := m.jobs[m.order[index]]
		result = append(result, m.snapshot(state))
	}
	return result
}

// Get returns one job.
func (m *Manager) Get(id string) (Job, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	state, ok := m.jobs[id]
	if !ok {
		return Job{}, false
	}
	return m.snapshot(state), true
}

// Cancel requests cancellation of a running job.
func (m *Manager) Cancel(id string) bool {
	m.mu.RLock()
	state, ok := m.jobs[id]
	m.mu.RUnlock()
	if !ok {
		return false
	}
	state.mu.Lock()
	running := state.view.Status == StatusRunning || state.view.Status == StatusPending
	state.mu.Unlock()
	if running {
		state.cancel()
	}
	return running
}

// Close marks the manager closed (no new jobs) and cancels running
// jobs.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	m.closed = true
	for _, state := range m.jobs {
		if state.view.Status == StatusRunning {
			state.cancel()
		}
	}
}

func (m *Manager) update(state *jobState, status string, percent int, message string) {
	state.mu.Lock()
	if state.view.Status != StatusRunning && state.view.Status != StatusPending {
		state.mu.Unlock()
		return
	}
	if status != "" {
		state.view.Status = status
	}
	if percent > 100 {
		percent = 100
	}
	state.view.Percent = percent
	state.view.Message = message
	statusNow := state.view.Status
	percentNow := state.view.Percent
	state.mu.Unlock()
	m.emitJob(m.emit, state, statusNow, percentNow, message)
}

func (m *Manager) finish(state *jobState, err error) {
	status := StatusDone
	var message string
	switch {
	case err == nil:
	case errors.Is(err, context.Canceled):
		status = StatusCancelled
	default:
		status = StatusError
		message = errText(err)
	}
	state.mu.Lock()
	state.view.Status = status
	state.view.Error = message
	now := time.Now().UTC()
	state.view.FinishedAt = &now
	if status == StatusDone {
		state.view.Percent = 100
	}
	state.mu.Unlock()
	m.emitJob(m.emit, state, status, state.view.Percent, message)
}

func (m *Manager) snapshot(state *jobState) Job {
	state.mu.Lock()
	defer state.mu.Unlock()
	view := state.view
	if view.Data == nil {
		view.Data = map[string]any{}
	}
	return view
}

func (m *Manager) emitJob(emit func(events.Event), state *jobState, status string, percent int, message string) {
	if emit == nil {
		return
	}
	state.mu.Lock()
	view := state.view
	state.mu.Unlock()
	emit(events.Event{
		Type: events.TypeJobProgress,
		Data: map[string]any{
			"job_id": view.ID, "name": view.Name, "status": status,
			"percent": percent, "message": message, "error": view.Error,
		},
	})
}

// newJobID generates a random hex id.
func newJobID() (string, error) {
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("job id: %w", err)
	}
	return hex.EncodeToString(raw), nil
}
