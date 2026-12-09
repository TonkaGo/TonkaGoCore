package core

import (
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// BlockSchedule is a half-open visibility interval. Its zero value is
// unbounded. It does not prescribe a persisted block representation.
type BlockSchedule struct {
	start *time.Time
	end   *time.Time
}

// NewBlockSchedule accepts nil for an open boundary and otherwise requires an
// RFC3339 instant with a known offset, including seconds and at most
// nanosecond precision. Local wall times must be resolved by the caller.
func NewBlockSchedule(start, end *string) (BlockSchedule, error) {
	var schedule BlockSchedule
	for i, value := range []*string{start, end} {
		if value == nil {
			continue
		}
		instant, err := parseBlockInstant(*value)
		if err != nil {
			return BlockSchedule{}, fmt.Errorf("block schedule boundary %d: %w", i, err)
		}
		if i == 0 {
			schedule.start = &instant
		} else {
			schedule.end = &instant
		}
	}
	if schedule.start != nil && schedule.end != nil && !schedule.start.Before(*schedule.end) {
		return BlockSchedule{}, fmt.Errorf("block schedule start must precede end")
	}
	return schedule, nil
}

func parseBlockInstant(value string) (time.Time, error) {
	const syntax = `^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?(Z|[+-][0-9]{2}:[0-9]{2})$`
	if len(value) < 20 || len(value) > 35 {
		return time.Time{}, fmt.Errorf("expected RFC3339 instant with explicit known offset")
	}
	if matched, _ := regexp.MatchString(syntax, value); !matched || value[:4] == "0000" {
		return time.Time{}, fmt.Errorf("expected RFC3339 instant with explicit known offset")
	}
	if value[len(value)-1] != 'Z' {
		offset := value[len(value)-6:]
		hours, _ := strconv.Atoi(offset[1:3])
		minutes, _ := strconv.Atoi(offset[4:6])
		if hours > 23 || minutes > 59 || offset == "-00:00" {
			return time.Time{}, fmt.Errorf("invalid or unknown timezone offset")
		}
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid RFC3339 instant: %w", err)
	}
	return parsed.UTC(), nil
}

// VisibleAt reports whether now is in [start, end).
func (s BlockSchedule) VisibleAt(now time.Time) bool {
	return (s.start == nil || !now.Before(*s.start)) && (s.end == nil || now.Before(*s.end))
}

// NextTransition returns the earliest boundary strictly after now. A caller
// rendering multiple blocks must consider every schedule, including hidden
// blocks, and check whether that boundary passed during rendering before
// caching the result.
func (s BlockSchedule) NextTransition(now time.Time) (time.Time, bool) {
	for _, boundary := range []*time.Time{s.start, s.end} {
		if boundary != nil && boundary.After(now) {
			return *boundary, true
		}
	}
	return time.Time{}, false
}
