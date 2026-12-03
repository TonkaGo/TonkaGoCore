package versioning

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func decode(t *testing.T, raw string) any {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatalf("invalid test JSON: %v", err)
	}
	return value
}

func TestCanonicalJSONSortsKeysAndNormalizesNumbers(t *testing.T) {
	value := decode(t, `{"z": 1.0, "a": [true, null, "x"], "m": 2, "b": {"y": 1, "x": -0.5}}`)
	canonical, err := CanonicalJSON(value)
	if err != nil {
		t.Fatalf("canonical: %v", err)
	}
	want := `{"a":[true,null,"x"],"b":{"x":-0.5,"y":1},"m":2,"z":1}`
	if string(canonical) != want {
		t.Fatalf("canonical = %s, want %s", canonical, want)
	}
}

func TestContentHashIsStableAcrossKeyOrderAndNumberForm(t *testing.T) {
	first := decode(t, `{"a": 1, "b": {"c": 2}}`)
	second := decode(t, `{"b": {"c": 2}, "a": 1}`)
	third := decode(t, `{"a": 1.0, "b": {"c": 2}}`)

	hash, err := ContentHash(first)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	for _, other := range []any{second, third} {
		otherHash, err := ContentHash(other)
		if err != nil {
			t.Fatalf("hash: %v", err)
		}
		if otherHash != hash {
			t.Fatalf("hash %s differs for %s", otherHash, other)
		}
	}
	if len(hash) != 64 {
		t.Fatalf("hash length = %d, want 64 hex characters", len(hash))
	}
}

func TestCanonicalJSONAcceptsNormalizedValuesAndRejectsTheRest(t *testing.T) {
	// The field validators normalize ids to int64 and decimal numbers to
	// float64; both must hash canonically.
	hash, err := ContentHash([]any{int64(12), 1.5, 2.0})
	if err != nil {
		t.Fatalf("normalized values: %v", err)
	}
	expected, err := ContentHash(decode(t, `[12, 1.5, 2]`))
	if err != nil {
		t.Fatalf("expected: %v", err)
	}
	if hash != expected {
		t.Fatalf("hash %s != %s", hash, expected)
	}

	if _, err := CanonicalJSON(struct{}{}); err == nil {
		t.Fatal("unsupported value must be rejected")
	}
}

func TestDiffReportsAddedRemovedAndChanged(t *testing.T) {
	old := decode(t, `{"title": "alt", "gone": 1, "same": true, "body": {"a": 1}}`).(map[string]any)
	new := decode(t, `{"title": "neu", "extra": 2, "same": true, "body": {"a": 2}}`).(map[string]any)

	entries := Diff(old, new)
	want := []struct {
		field string
		kind  DiffKind
	}{
		{"body", DiffChanged},
		{"extra", DiffAdded},
		{"gone", DiffRemoved},
		{"title", DiffChanged},
	}
	if len(entries) != len(want) {
		t.Fatalf("entries = %d, want %d", len(entries), len(want))
	}
	for index, expected := range want {
		if entries[index].Field != expected.field || entries[index].Kind != expected.kind {
			t.Fatalf("entry %d = %s/%s, want %s/%s", index, entries[index].Field, entries[index].Kind, expected.field, expected.kind)
		}
	}
}

func TestDiffIgnoresEqualValuesAndNilSnapshots(t *testing.T) {
	old := decode(t, `{"a": [1, 2], "b": "x"}`).(map[string]any)
	same := decode(t, `{"b": "x", "a": [1, 2]}`).(map[string]any)
	if entries := Diff(old, same); len(entries) != 0 {
		t.Fatalf("equal snapshots must not diff: %v", entries)
	}
	if entries := Diff(nil, map[string]any{"a": 1}); len(entries) != 1 || entries[0].Kind != DiffAdded {
		t.Fatalf("nil old must diff as added: %v", entries)
	}
}

func TestSelectCleanupCandidates(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	daysAgo := func(days int) time.Time {
		return now.AddDate(0, 0, -days)
	}
	// 1..7: saves, 3 is the newest publish version, 5 is pinned.
	versions := []VersionMeta{
		{Number: 7, Kind: KindSave, CreatedAt: now.Add(-time.Hour)},
		{Number: 6, Kind: KindSave, CreatedAt: now.Add(-2 * time.Hour)},
		{Number: 5, Kind: KindSave, Pinned: true, CreatedAt: now.Add(-3 * time.Hour)},
		{Number: 4, Kind: KindSave, CreatedAt: now.Add(-4 * time.Hour)},
		{Number: 3, Kind: KindPublish, CreatedAt: daysAgo(40)},
		{Number: 2, Kind: KindSave, CreatedAt: daysAgo(41)},
		{Number: 1, Kind: KindSave, CreatedAt: daysAgo(42)},
	}

	candidates := SelectCleanupCandidates(versions, 3, 30, now)
	// Kept: 7, 6, 5 (newest three steps), 4 (younger than 30 days),
	// 3 (newest publish). Deletable: 2 and 1.
	if len(candidates) != 2 || candidates[0] != 2 || candidates[1] != 1 {
		t.Fatalf("candidates = %v, want [2 1]", candidates)
	}

	// keepSteps dominates: with a high step count nothing is deleted.
	if candidates := SelectCleanupCandidates(versions, 10, 30, now); len(candidates) != 0 {
		t.Fatalf("candidates = %v, want none", candidates)
	}

	// keepSteps=0 clamps to 1: only the newest is protected by steps.
	if candidates := SelectCleanupCandidates(versions[:2], 0, 0, now); len(candidates) != 1 || candidates[0] != 6 {
		t.Fatalf("candidates = %v, want [6]", candidates)
	}

	// An unpublish version can be cleaned like a save once it is neither
	// among the newest steps nor the newest publish version.
	withUnpublish := []VersionMeta{
		{Number: 4, Kind: KindSave, CreatedAt: now.Add(-time.Hour)},
		{Number: 3, Kind: KindPublish, CreatedAt: daysAgo(40)},
		{Number: 2, Kind: KindUnpublish, CreatedAt: daysAgo(60)},
		{Number: 1, Kind: KindSave, CreatedAt: daysAgo(61)},
	}
	candidates = SelectCleanupCandidates(withUnpublish, 1, 30, now)
	if len(candidates) != 2 || candidates[0] != 2 || candidates[1] != 1 {
		t.Fatalf("candidates = %v, want [2 1]", candidates)
	}
}

func TestKeepStepsVersionsAreNeverDeletedEvenWhenOld(t *testing.T) {
	// The default retention (10 steps, 30 days): ten versions older than
	// 30 days must survive the KEEP_DAYS rule because the KEEP_STEPS
	// window always wins. Only versions outside the window age out.
	now := time.Now().UTC()
	var versions []VersionMeta
	for number := 1; number <= 15; number++ {
		versions = append(versions, VersionMeta{
			Number:    number,
			Kind:      KindSave,
			CreatedAt: now.AddDate(0, 0, -100),
		})
	}

	candidates := SelectCleanupCandidates(versions, 10, 30, now)
	if len(candidates) != 5 {
		t.Fatalf("candidates = %v, want the five oldest outside the steps window", candidates)
	}
	for _, number := range candidates {
		if number > 5 {
			t.Fatalf("candidate %d is inside the newest 10 steps", number)
		}
	}

	// Raising the steps above the history length deletes nothing.
	if candidates := SelectCleanupCandidates(versions, 15, 30, now); len(candidates) != 0 {
		t.Fatalf("candidates = %v, want none", candidates)
	}
}

func TestNewestPublishVersionIsNeverDeleted(t *testing.T) {
	now := time.Now().UTC()
	versions := []VersionMeta{
		{Number: 2, Kind: KindSave, CreatedAt: now.Add(-time.Hour)},
		{Number: 1, Kind: KindPublish, CreatedAt: now.Add(-2 * time.Hour)},
	}
	if candidates := SelectCleanupCandidates(versions, 1, 0, now); len(candidates) != 0 {
		t.Fatalf("candidates = %v, want none", candidates)
	}
}
