package jobs

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestSchedulerLeaderProbeGatesRuns(t *testing.T) {
	s := NewScheduler()
	var leader atomic.Bool
	s.SetLeaderProbe(func(ctx context.Context) bool { return leader.Load() })
	var runs atomic.Int64
	err := s.Register(CronJob{
		Name:  "t:job",
		Every: 20 * time.Millisecond,
		Run: func(ctx context.Context) error {
			runs.Add(1)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Start(context.Background())
	defer s.Stop()

	time.Sleep(250 * time.Millisecond)
	if got := runs.Load(); got != 0 {
		t.Fatalf("runs while not leader = %d, want 0", got)
	}
	skipped := false
	for _, status := range s.Status() {
		if status.Name == "t:job" && status.Skipped > 0 {
			skipped = true
		}
	}
	if !skipped {
		t.Fatal("expected skipped counter while not leader")
	}

	leader.Store(true)
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) && runs.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if runs.Load() == 0 {
		t.Fatal("job never ran after becoming leader")
	}
}
