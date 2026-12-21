package jobs

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSchedulerLogsLifecycle(t *testing.T) {
	scheduler := NewScheduler()
	if err := scheduler.Register(CronJob{
		Name: "failer", Bundle: "demo", Every: time.Hour,
		Run: func(context.Context) error { return errors.New("boom") },
	}); err != nil {
		t.Fatal(err)
	}
	scheduler.Start(context.Background())
	defer scheduler.Stop()
	if err := scheduler.RunNow("failer"); err != nil && !errors.Is(err, ErrJobRunning) {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		entries := scheduler.Logs(10)
		found := false
		for _, entry := range entries {
			if entry.Job == "failer" && entry.Level == "error" && entry.Message == "Job failed." {
				found = true
			}
		}
		if found {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no error log entry: %+v", entries)
		}
		time.Sleep(5 * time.Millisecond)
	}
	entries := scheduler.Logs(10)
	if len(entries) == 0 || entries[0].Level != "error" {
		t.Fatalf("newest first = %+v", entries)
	}
	if entries[0].Bundle != "demo" {
		t.Fatalf("bundle = %q", entries[0].Bundle)
	}
}
