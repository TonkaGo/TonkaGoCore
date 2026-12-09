package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestDrainNewsletterRoundStopsOnEmptyQueue(t *testing.T) {
	calls := 0
	process := func(context.Context) (bool, error) {
		calls++
		return calls < 3, nil
	}
	sent, err := drainNewsletterRound(context.Background(), process)
	if err != nil || sent != 2 || calls != 3 {
		t.Fatalf("sent = %d, calls = %d, err = %v", sent, calls, err)
	}
}

func TestDrainNewsletterRoundReportsFirstError(t *testing.T) {
	calls := 0
	process := func(context.Context) (bool, error) {
		calls++
		return true, errors.New("smtp down")
	}
	sent, err := drainNewsletterRound(context.Background(), process)
	if err == nil || sent != 0 || calls != 1 {
		t.Fatalf("sent = %d, calls = %d, err = %v", sent, calls, err)
	}
}

func TestDrainNewsletterRoundHonorsCap(t *testing.T) {
	calls := 0
	process := func(context.Context) (bool, error) {
		calls++
		return true, nil
	}
	sent, err := drainNewsletterRound(context.Background(), process)
	if err != nil || sent != newsletterRoundCap || calls != newsletterRoundCap {
		t.Fatalf("sent = %d, calls = %d, err = %v", sent, calls, err)
	}
}

func TestRunNewsletterDispatcherDrainsRoundsAndStops(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	work := 2
	process := func(context.Context) (bool, error) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		sent := work > 0
		if sent {
			work--
		}
		return sent, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		RunNewsletterDispatcher(ctx, process, 5*time.Millisecond)
		close(done)
	}()
	// The first round drains both deliveries; later rounds see an empty
	// queue (one extra call each). Wait until the round finished.
	deadline := time.Now().Add(2 * time.Second)
	for {
		mu.Lock()
		callsNow, workNow := calls, work
		mu.Unlock()
		if callsNow >= 3 && workNow == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("dispatcher did not drain: calls = %d, work = %d", callsNow, workNow)
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("dispatcher did not stop after cancel")
	}
}
