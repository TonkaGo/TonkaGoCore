package jobs_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/events"
	"github.com/TonkaGo/TonkaGoCore/internal/jobs"
)

func TestJobLifecycleWithProgressAndEvents(t *testing.T) {
	hub := events.NewHub()
	defer hub.Close()
	manager := jobs.NewManager(func(event events.Event) { hub.Publish(event) })

	// Subscribe first so no event is missed.
	_, channel := hub.Subscribe()

	jobID, err := manager.Start("reindex", func(ctx context.Context, report jobs.Reporter) error {
		report(25, "halfway")
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
		report(100, "")
		return nil
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	// Wait for completion and check the final state.
	deadline := time.Now().Add(2 * time.Second)
	for {
		job, ok := manager.Get(jobID)
		if ok && job.Status == jobs.StatusDone {
			if job.Percent != 100 {
				t.Fatalf("percent = %d", job.Percent)
			}
			if job.FinishedAt == nil {
				t.Fatal("finished_at missing")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not finish: %+v", job)
		}
		time.Sleep(5 * time.Millisecond)
	}

	// The hub must have received running + progress + done events.
	progress := 0
	done := false
	deadline = time.Now().Add(time.Second)
	for !done {
		select {
		case event := <-channel:
			if event.Type != events.TypeJobProgress {
				continue
			}
			if event.Data["job_id"] != jobID {
				t.Fatalf("event job_id = %v", event.Data["job_id"])
			}
			if event.Data["status"] == jobs.StatusDone {
				done = true
			}
			progress++
		case <-time.After(time.Until(deadline)):
			t.Fatalf("job events missing (progress=%d)", progress)
		}
	}
	if progress < 2 {
		t.Fatalf("progress events = %d", progress)
	}
}

func TestJobCancellationAndError(t *testing.T) {
	hub := events.NewHub()
	defer hub.Close()
	manager := jobs.NewManager(nil)

	cancelledID, err := manager.Start("slow", func(ctx context.Context, _ jobs.Reporter) error {
		<-ctx.Done()
		return ctx.Err()
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if !manager.Cancel(cancelledID) {
		t.Fatal("cancel must find the running job")
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		job, _ := manager.Get(cancelledID)
		if job.Status == jobs.StatusCancelled || job.Status == jobs.StatusError {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not finish after cancel: %+v", job)
		}
		time.Sleep(5 * time.Millisecond)
	}

	failedID, err := manager.Start("failing", func(_ context.Context, _ jobs.Reporter) error {
		return errors.New("boom")
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for {
		job, _ := manager.Get(failedID)
		if job.Status == jobs.StatusError {
			if job.Error != "Job failed." {
				t.Fatalf("error = %q", job.Error)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not fail: %+v", job)
		}
		time.Sleep(5 * time.Millisecond)
	}

	// List returns both jobs and finished jobs cannot be cancelled again.
	if got := len(manager.List()); got != 2 {
		t.Fatalf("list = %d", got)
	}
	if manager.Cancel(failedID) {
		t.Fatal("finished job must not be cancellable")
	}
	if _, ok := manager.Get("unknown"); ok {
		t.Fatal("unknown job id must not resolve")
	}
}
