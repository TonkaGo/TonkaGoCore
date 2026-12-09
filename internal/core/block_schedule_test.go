package core_test

import (
	"testing"
	"time"

	"github.com/tonkago/tonkago/internal/core"
)

func stringPointer(value string) *string { return &value }

func TestBlockScheduleVisibilityAndTransitions(t *testing.T) {
	schedule, err := core.NewBlockSchedule(stringPointer("2026-10-25T02:30:00+02:00"), stringPointer("2026-10-25T02:30:00+01:00"))
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 10, 25, 0, 30, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	for _, tc := range []struct {
		name    string
		now     time.Time
		visible bool
		next    time.Time
		hasNext bool
	}{
		{"before", start.Add(-time.Nanosecond), false, start, true},
		{"start", start, true, end, true},
		{"inside", end.Add(-time.Nanosecond), true, end, true},
		{"end", end, false, time.Time{}, false},
		{"after", end.Add(time.Second), false, time.Time{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := schedule.VisibleAt(tc.now); got != tc.visible {
				t.Fatalf("VisibleAt = %v, want %v", got, tc.visible)
			}
			next, ok := schedule.NextTransition(tc.now)
			if ok != tc.hasNext || !next.Equal(tc.next) {
				t.Fatalf("NextTransition = %v, %v; want %v, %v", next, ok, tc.next, tc.hasNext)
			}
		})
	}
}

func TestBlockScheduleOpenBoundaries(t *testing.T) {
	instant := "2027-01-01T00:00:00.123456789Z"
	at := time.Date(2027, 1, 1, 0, 0, 0, 123456789, time.UTC)
	for _, tc := range []struct {
		name          string
		start, end    *string
		before, after bool
	}{
		{"unbounded", nil, nil, true, true},
		{"start only", &instant, nil, false, true},
		{"end only", nil, &instant, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schedule, err := core.NewBlockSchedule(tc.start, tc.end)
			if err != nil {
				t.Fatal(err)
			}
			if schedule.VisibleAt(at.Add(-time.Nanosecond)) != tc.before || schedule.VisibleAt(at) != tc.after {
				t.Fatal("incorrect open-boundary visibility")
			}
			next, ok := schedule.NextTransition(at.Add(-time.Nanosecond))
			if tc.start == nil && tc.end == nil {
				if ok {
					t.Fatal("unbounded schedule has a transition")
				}
			} else if !ok || !next.Equal(at) {
				t.Fatalf("transition = %v, %v", next, ok)
			}
		})
	}
}

func TestBlockScheduleRejectsInvalidBoundaries(t *testing.T) {
	for _, value := range []string{
		"", "2026-01-01", "2026-01-01T12:00:00",
		"2026-01-01T12:00:00-00:00", "2026-01-01T12:00:00+24:00",
		"2026-01-01T12:00:00+01:60", "2026-02-30T12:00:00Z",
		"0000-01-01T00:00:00Z", "2026-01-01T12:00:00.1234567890Z",
		"2026-01-01T12:00:00,1Z", "2026-01-01t12:00:00z",
	} {
		t.Run(value, func(t *testing.T) {
			if _, err := core.NewBlockSchedule(&value, nil); err == nil {
				t.Fatal("accepted invalid boundary")
			}
			if _, err := core.NewBlockSchedule(nil, &value); err == nil {
				t.Fatal("accepted invalid end")
			}
		})
	}
	for _, end := range []string{"2026-01-01T12:00:00Z", "2026-01-01T11:00:00Z", "2026-01-01T13:00:00+01:00"} {
		if _, err := core.NewBlockSchedule(stringPointer("2026-01-01T12:00:00Z"), &end); err == nil {
			t.Fatalf("accepted end %q not after start", end)
		}
	}
}
