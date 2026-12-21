package jobs

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestSchedulerRunsIntervalJob(t *testing.T) {
	scheduler := NewScheduler()
	var runs atomic.Int64
	if err := scheduler.Register(CronJob{
		Name:  "counter",
		Every: 10 * time.Millisecond,
		Run: func(context.Context) error {
			runs.Add(1)
			return nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := scheduler.Register(CronJob{Name: "counter", Every: time.Second, Run: func(context.Context) error { return nil }}); err == nil {
		t.Fatal("duplicate registration accepted")
	}
	if err := scheduler.Register(CronJob{Name: "bad", DailyAt: "25:99", Run: func(context.Context) error { return nil }}); err == nil {
		t.Fatal("invalid daily time accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	scheduler.Start(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for runs.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	scheduler.Stop()
	if runs.Load() < 2 {
		t.Fatalf("runs = %d, want at least 2", runs.Load())
	}
	status := scheduler.Status()
	if len(status) != 1 || status[0].Name != "counter" || status[0].Runs < 2 {
		t.Fatalf("status = %+v", status)
	}
	if err := scheduler.RunNow("missing"); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("RunNow missing = %v", err)
	}
}

func TestSchedulerRecoversPanicsAndSkipsOverlaps(t *testing.T) {
	scheduler := NewScheduler()
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	if err := scheduler.Register(CronJob{
		Name:  "panic",
		Every: time.Hour,
		Run: func(context.Context) error {
			panic("boom")
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := scheduler.Register(CronJob{
		Name:  "slow",
		Every: time.Hour,
		Run: func(ctx context.Context) error {
			started <- struct{}{}
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	}); err != nil {
		t.Fatal(err)
	}
	scheduler.Start(context.Background())
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		scheduler.Stop()
		t.Fatal("slow job did not start")
	}
	if err := scheduler.RunNow("slow"); !errors.Is(err, ErrJobRunning) {
		t.Fatalf("RunNow overlapping = %v, want ErrJobRunning", err)
	}
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for {
		status := scheduler.Status()
		var panicStatus *ScheduledJob
		for i := range status {
			if status[i].Name == "panic" {
				panicStatus = &status[i]
			}
		}
		if panicStatus != nil && panicStatus.Last != nil && panicStatus.Last.Error != "" {
			break
		}
		if time.Now().After(deadline) {
			scheduler.Stop()
			t.Fatalf("panic not recorded: %+v", status)
		}
		time.Sleep(5 * time.Millisecond)
	}
	scheduler.Stop()
}

func TestSchedulerJobNameInContext(t *testing.T) {
	ctx := t.Context()
	job := CronJob{Name: "example:sync", Run: func(run context.Context) error {
		if CronName(run) != "example:sync" {
			t.Fatal("missing job name")
		}
		return nil
	}}
	if err := callCronRun(ctx, job); err != nil || CronName(ctx) != "" {
		t.Fatal("scheduler context leaked", err)
	}
}
